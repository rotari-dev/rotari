package notifydelivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/rotari-dev/rotari/internal/notification"
)

// SendWebhook posts batch to the Webhook settings name, encoded in their
// format. baseDir is the run's basedir, for the batch's links.
func SendWebhook(ctx context.Context, settings notification.WebhookSettings, baseDir string, batch notification.Batch) error {
	parsed, err := url.Parse(settings.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("invalid %s URL", WebhookURLVariable)
	}
	payload := notification.NewPayload(batch, settings.Fields, settings.WebURL, baseDir)
	encoder, ok := webhookEncoders[normalizeWebhookFormat(settings.Format)]
	if !ok {
		return fmt.Errorf("unsupported webhook format %q", settings.Format)
	}
	encodedPayload, err := encoder.Encode(payload)
	if err != nil {
		return fmt.Errorf("cannot prepare webhook notification: %w", err)
	}
	data, err := json.Marshal(encodedPayload)
	if err != nil {
		return fmt.Errorf("cannot encode webhook notification: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, settings.URL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("cannot create webhook notification: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		// The URL may hold a secret token; report the failure without it.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return fmt.Errorf("webhook notification failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("webhook notification returned HTTP %d", response.StatusCode)
	}
	return nil
}
