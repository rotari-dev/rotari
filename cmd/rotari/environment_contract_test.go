package main

import (
	"flag"
	"slices"
	"testing"

	"github.com/rotari-dev/rotari/internal/notifydelivery"
)

func TestConfirmationEnvironmentVariablesCannotBypassSafety(t *testing.T) {
	for _, command := range []string{"cancel", "suspend", "resume"} {
		t.Run(command, func(t *testing.T) {
			t.Setenv(cliCommandEnvironmentVariable(command, "yes"), "true")
			fs := flag.NewFlagSet(command, flag.ContinueOnError)
			yes := cliBool(fs, "yes", false)
			if *yes {
				t.Fatal("environment must not bypass explicit confirmation")
			}
			if err := fs.Parse([]string{"--yes"}); err != nil {
				t.Fatal(err)
			}
			if !*yes {
				t.Fatal("explicit --yes must remain supported")
			}
		})
	}
}

// A notification command is not given the variables that describe the job
// its run was started in: those a job or array task gets that are not
// command defaults, and the job's own ID and name, which are.
func TestNotificationCommandWithholdsEveryJobVariable(t *testing.T) {
	var want []string
	for _, definition := range environmentDefinitions() {
		describesJob := (definition.Job || definition.Array) && !definition.CLIDefault
		if describesJob || definition.Name == envJobID || definition.Name == envJobName {
			want = append(want, definition.Name)
		}
	}
	got := slices.Clone(notifydelivery.JobVariables)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("notifydelivery.JobVariables = %q, want %q", got, want)
	}
}
