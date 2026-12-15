package model

import (
	"reflect"
	"strings"
	"testing"
)

// prerequisitesQueue has every kind of job a dependency can name: a plain
// named job, an unnamed job, an unnamed array, two matrix members, and an
// unnamed stage member.
func prerequisitesQueue(dependent QueuedCommand) []QueuedCommand {
	dimensions := []MatrixDimension{{Name: "SEED", Values: []string{"1", "2"}}}
	return []QueuedCommand{
		{ID: "a00000001", Name: "prepare", Command: []string{"true"}},
		{ID: "a00000002", Command: []string{"true"}},
		{ID: "a00000003", Command: []string{"true"}, Array: &ArraySpec{First: 0, Last: 1}},
		{ID: "a00000004", Name: "train-SEED1", Command: []string{"true"}, Environment: []string{"SEED=1"}, Matrix: &MatrixSpec{GroupID: "g", BaseName: "train", Dimensions: dimensions, Values: []MatrixValue{{Name: "SEED", Value: "1"}}}},
		{ID: "a00000005", Name: "train-SEED2", Command: []string{"true"}, Environment: []string{"SEED=2"}, Matrix: &MatrixSpec{GroupID: "g", BaseName: "train", Dimensions: dimensions, Values: []MatrixValue{{Name: "SEED", Value: "2"}}}},
		{ID: "a00000006", Stage: "setup", Command: []string{"true"}},
		dependent,
	}
}

func TestQueueToJobsResolvesNamesAndJobIDs(t *testing.T) {
	for _, test := range []struct {
		name      string
		dependsOn []string
		want      []string
	}{
		{name: "job name", dependsOn: []string{"prepare"}, want: []string{"a00000001"}},
		{name: "named job ID", dependsOn: []string{"a00000001"}, want: []string{"a00000001"}},
		{name: "unnamed job ID", dependsOn: []string{"a00000002"}, want: []string{"a00000002"}},
		{name: "array ID stands for every task", dependsOn: []string{"a00000003"}, want: []string{"a00000003-0", "a00000003-1"}},
		{name: "matrix member ID stands for that member", dependsOn: []string{"a00000005"}, want: []string{"a00000005"}},
		{name: "matrix name", dependsOn: []string{"train"}, want: []string{"a00000004", "a00000005"}},
		{name: "unnamed stage member ID", dependsOn: []string{"a00000006"}, want: []string{"a00000006"}},
		{name: "name and ID of one job once", dependsOn: []string{"prepare", "a00000001"}, want: []string{"a00000001"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			commands := prerequisitesQueue(QueuedCommand{ID: "b00000001", Command: []string{"true"}, DependsOn: test.dependsOn})
			if err := ValidateQueueDependencies(commands); err != nil {
				t.Fatal(err)
			}
			jobs := QueueToJobs(commands)
			dependent := jobs[len(jobs)-1]
			if !reflect.DeepEqual(dependent.Prerequisites, test.want) {
				t.Fatalf("prerequisites = %q, want %q", dependent.Prerequisites, test.want)
			}
		})
	}
	commands := prerequisitesQueue(QueuedCommand{ID: "b00000001", Command: []string{"true"}, DependsOnFinished: []string{"a00000003"}})
	jobs := QueueToJobs(commands)
	if got := jobs[len(jobs)-1].FinishedPrerequisites; !reflect.DeepEqual(got, []string{"a00000003-0", "a00000003-1"}) {
		t.Fatalf("finished prerequisites = %q", got)
	}
}

func TestValidateQueueDependenciesRefusesBadIDReferences(t *testing.T) {
	for _, test := range []struct {
		name    string
		mutate  func([]QueuedCommand) []QueuedCommand
		wantErr string
	}{
		{name: "unknown ID", mutate: func(commands []QueuedCommand) []QueuedCommand {
			commands[len(commands)-1].DependsOn = []string{"ffffffff0"}
			return commands
		}, wantErr: `job "b00000001" depends on unknown job "ffffffff0"`},
		{name: "own ID", mutate: func(commands []QueuedCommand) []QueuedCommand {
			commands[len(commands)-1].DependsOn = []string{"b00000001"}
			return commands
		}, wantErr: `job "b00000001" depends on itself`},
		{name: "cycle through an ID and a name", mutate: func(commands []QueuedCommand) []QueuedCommand {
			commands[len(commands)-1].DependsOn = []string{"prepare"}
			commands[0].DependsOn = []string{"b00000001"}
			return commands
		}, wantErr: "dependency cycle detected"},
		{name: "array task ID", mutate: func(commands []QueuedCommand) []QueuedCommand {
			commands[len(commands)-1].DependsOnFinished = []string{"a00000003-1"}
			return commands
		}, wantErr: `job "b00000001" depends on "a00000003-1", a task of array "a00000003": depend on the whole array, or use --depends-on-task`},
		{name: "job name that is another job's ID", mutate: func(commands []QueuedCommand) []QueuedCommand {
			commands[len(commands)-1].Name = "a00000002"
			return commands
		}, wantErr: `job name "a00000002" is also the ID of another job in the queue`},
		{name: "job name that is a task ID", mutate: func(commands []QueuedCommand) []QueuedCommand {
			commands[len(commands)-1].Name = "a00000003-0"
			return commands
		}, wantErr: `job name "a00000003-0" is also the ID of another job in the queue`},
		{name: "stage name that is a job ID", mutate: func(commands []QueuedCommand) []QueuedCommand {
			commands[len(commands)-1].Stage = "a00000001"
			return commands
		}, wantErr: `stage name "a00000001" is also the ID of another job in the queue`},
	} {
		t.Run(test.name, func(t *testing.T) {
			commands := test.mutate(prerequisitesQueue(QueuedCommand{ID: "b00000001", Command: []string{"true"}}))
			err := ValidateQueueDependencies(commands)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("error = %v, want %q", err, test.wantErr)
			}
		})
	}
}

func TestJobNamedAsItsOwnIDIsAccepted(t *testing.T) {
	commands := []QueuedCommand{
		{ID: "a00000001", Name: "a00000001", Command: []string{"true"}},
		{ID: "a00000002", Command: []string{"true"}, DependsOn: []string{"a00000001"}},
	}
	if err := ValidateQueueDependencies(commands); err != nil {
		t.Fatal(err)
	}
	if got := QueueToJobs(commands)[1].Prerequisites; !reflect.DeepEqual(got, []string{"a00000001"}) {
		t.Fatalf("prerequisites = %q", got)
	}
}

func TestNameDependencyIDs(t *testing.T) {
	commands := []QueuedCommand{{ID: "a00000001", Name: "prepare"}, {ID: "a00000002"}}
	got := NameDependencyIDs([]string{"a00000001", "a00000002", "prepare"}, commands)
	if want := []string{"a00000001 (prepare)", "a00000002", "prepare"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("NameDependencyIDs = %q, want %q", got, want)
	}
}
