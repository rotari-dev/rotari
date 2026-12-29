package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/rotari-dev/rotari/internal/autocontinue"
	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/probehosts"
	"github.com/rotari-dev/rotari/internal/queueschedule"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/webui"
)

// schedulerCommand runs periodic work without the Web UI. It is left out of
// help, completion, the schema, and the guides: rotari web is where users run
// it.
const schedulerCommand = "__scheduler"

// newScheduler returns the periodic work of the state directories baseDirs
// lists at each pass, and of clusters.
func newScheduler(baseDirs func() []string, clusters *autocontinue.Kind) (*periodic.Scheduler, error) {
	rotariPath, err := probeHostsBinary()
	if err != nil {
		return nil, fmt.Errorf("cannot find the rotari binary the probe jobs run: %w", err)
	}
	probes := probehosts.NewKind(baseDirs, rotariPath, executor.ListNodes)
	queues := queueschedule.NewKind(baseDirs, rotariPath, validateExecutorCommand)
	queues.Logf = func(format string, args ...any) { fmt.Printf("queues: "+format+"\n", args...) }
	probes.Logf = func(format string, args ...any) { fmt.Printf("probe-hosts: "+format+"\n", args...) }
	clusters.Logf = func(format string, args ...any) { fmt.Printf("clusters: "+format+"\n", args...) }
	// A cluster that does not answer takes a while, so the others go first.
	return periodic.New(queues, probes, clusters), nil
}

// newClusters returns the clusters of the global config directory, whose
// checks are recorded in the default master directory.
func newClusters() (*autocontinue.Kind, error) {
	home, err := config.HomeDir()
	if err != nil {
		return nil, fmt.Errorf("locate %s: %w", autocontinue.FileName, err)
	}
	masterDir, err := state.ResolveMasterDir("")
	if err != nil {
		return nil, fmt.Errorf("resolve the master directory: %w", err)
	}
	return autocontinue.NewKind(filepath.Join(home, autocontinue.FileName), masterDir), nil
}

// startWebScheduler runs the periodic work of every state directory the
// registries list, and of their startup state directories, until the returned
// stop is called; each registry's Web UI shows it.
func startWebScheduler(registries []webui.Options, clusters *autocontinue.Kind) (*periodic.Scheduler, func(), error) {
	scheduler, err := newScheduler(func() []string {
		var all []string
		for _, scope := range registries {
			listed, err := scope.ReloadBaseDirs()
			if err != nil {
				listed = scope.BaseDirs
			}
			all = appendBaseDirs(all, scope.BaseDir, listed)
		}
		return all
	}, clusters)
	if err != nil {
		return nil, nil, err
	}
	for index := range registries {
		registries[index].Scheduler = scheduler
	}
	ctx, cancel := context.WithCancel(context.Background())
	go scheduler.Run(ctx)
	return scheduler, cancel, nil
}

// appendBaseDirs adds listed and current, when given, to all, each once.
func appendBaseDirs(all []string, current string, listed []string) []string {
	if current != "" {
		if absolute, err := filepath.Abs(current); err == nil {
			listed = append(slices.Clone(listed), absolute)
		}
	}
	for _, baseDir := range listed {
		if !slices.Contains(all, baseDir) {
			all = append(all, baseDir)
		}
	}
	return all
}

// stoppingSchedulesNotice says that a stopping server leaves the periodic
// work that is on undone, "" when none is.
func stoppingSchedulesNotice(on int) string {
	switch on {
	case 0:
		return ""
	case 1:
		return "1 scheduled task that is on no longer runs here; rotari web --detach keeps it running."
	}
	return fmt.Sprintf("%d scheduled tasks that are on no longer run here; rotari web --detach keeps them running.", on)
}

// cmdScheduler does the periodic work of the default state directory and the
// registered ones in the foreground until SIGINT or SIGTERM, finishing a pass
// that has begun. Beside a rotari web that does the same, each round is still
// started once.
func cmdScheduler(args []string) int {
	if len(args) != 0 {
		printError("usage: rotari " + schedulerCommand)
		return 1
	}
	baseDir, _, err := state.ResolveBaseDir("")
	if err != nil {
		printErrorf("failed to resolve state directory: %v", err)
		return 1
	}
	masterDir, err := state.ResolveMasterDir("")
	if err != nil {
		printErrorf("failed to resolve master directory: %v", err)
		return 1
	}
	registry := basedirregistry.Open(masterDir)
	known, err := registry.BaseDirs()
	if err != nil {
		printErrorf("failed to list registered base directories in %s: %v", masterDir, err)
		return 1
	}
	clusters, err := newClusters()
	if err != nil {
		printErrorf("cannot start the scheduler: %v", err)
		return 1
	}
	scheduler, err := newScheduler(func() []string {
		listed, err := registry.BaseDirs()
		if err != nil {
			fmt.Fprintf(os.Stderr, "WARNING: cannot read the registered base directories again: %v\n", err)
		} else {
			known = listed
		}
		return appendBaseDirs(nil, baseDir, known)
	}, clusters)
	if err != nil {
		printErrorf("cannot start the scheduler: %v", err)
		return 1
	}
	scheduler.Logf = func(format string, args ...any) { printWarningf("WARNING: "+format, args...) }
	interrupted := interruptSignal()
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-interrupted
		cancel()
	}()
	fmt.Println("rotari scheduler running; stop it with SIGINT or SIGTERM")
	scheduler.Run(ctx)
	return 0
}
