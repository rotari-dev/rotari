package notifydelivery

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/state"
)

// DeliverInterrupted delivers a run.interrupted event with the settings the
// run started with: to the command channel and, when webhook is set, to the
// Webhook, concurrently, both bounded by ctx. Only a stopping coordinator
// sends the Webhook.
func DeliverInterrupted(ctx context.Context, paths state.ProjectPaths, event notification.Event, webhook bool) error {
	settings, err := LoadRunSettings(paths, event.RunID)
	if err != nil {
		return err
	}
	event.Notify = state.RunNotify(store(), paths.BaseDir, paths.ProjectName, event.RunID)
	events := []notification.Event{event}
	var pending sync.WaitGroup
	problems := make(chan error, 2)
	send := func(deliver func() error) {
		pending.Add(1)
		go func() {
			defer pending.Done()
			if err := deliver(); err != nil {
				problems <- err
			}
		}()
	}
	if batch := notification.NewBatch(events, settings.Command.ChannelSettings, time.Now()); len(settings.Command.Argv) > 0 && !batch.Empty() {
		run, err := LoadCommandRun(paths, event.RunID, paths.BaseDir, settings.Webhook.WebURL)
		if err != nil {
			problems <- err
		} else {
			send(func() error { return RunCommand(ctx, settings.Command, run, batch) })
		}
	}
	if webhook {
		channel := WebhookChannel(settings)
		if batch := notification.NewBatch(events, channel.ChannelSettings, time.Now()); channel.URL != "" && !batch.Empty() {
			send(func() error { return SendWebhook(ctx, channel, paths.BaseDir, batch) })
		}
	}
	pending.Wait()
	close(problems)
	var errs []error
	for err := range problems {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
