package model

import (
	"reflect"
	"strings"
	"testing"
)

func TestSelectCommands(t *testing.T) {
	commands := []QueuedCommand{
		{ID: "a", Name: "prep", Stage: "setup"},
		{ID: "b", Name: "train-SEED1", Matrix: &MatrixSpec{GroupID: "g", BaseName: "train"}},
		{ID: "c", Name: "train-SEED2", Matrix: &MatrixSpec{GroupID: "g", BaseName: "train"}},
		{ID: "d", Name: "eval", Command: []string{"eval"}, Array: &ArraySpec{First: 1, Last: 2}},
	}
	for _, test := range []struct {
		name     string
		selector CommandSelector
		want     []int
		err      string
	}{
		{"ids", CommandSelector{IDs: []string{"c", "a"}}, []int{0, 2}, ""},
		{"name", CommandSelector{Name: "eval"}, []int{3}, ""},
		{"stage", CommandSelector{Stage: "setup"}, []int{0}, ""},
		{"matrix", CommandSelector{Matrix: "train"}, []int{1, 2}, ""},
		{"all", CommandSelector{All: true}, []int{0, 1, 2, 3}, ""},
		{"one id missing", CommandSelector{IDs: []string{"a", "x"}}, nil, `job ID "x" not found`},
		{"two ids missing", CommandSelector{IDs: []string{"y", "a", "x"}}, nil, `job IDs not found: "x", "y"`},
		{"no id found", CommandSelector{IDs: []string{"x"}}, nil, `job ID "x" not found`},
		{"name as id", CommandSelector{IDs: []string{"prep"}}, nil, `job ID "prep" not found; "prep" is a job name, and --job-id takes only job IDs: select it with --job-name (MCP job_name)`},
		{"names as ids", CommandSelector{IDs: []string{"prep", "x", "train-SEED1"}}, nil, `job IDs not found: "prep", "train-SEED1", "x"; "prep", "train-SEED1" are job names, and --job-id takes only job IDs: select them with --job-name (MCP job_name)`},
		{"unknown name", CommandSelector{Name: "nope"}, nil, `no job named "nope"`},
		{"array task id", CommandSelector{IDs: []string{"d-2"}}, nil, "d-2 is a task of array job d; select the array job d instead, which covers all 2 of its tasks"},
		{"array task name", CommandSelector{Name: "eval[1]"}, nil, "eval[1] is a task of array job d; select the array job d instead, which covers all 2 of its tasks"},
		{"unknown stage", CommandSelector{Stage: "train"}, nil, `no jobs in stage "train"`},
		{"unknown matrix", CommandSelector{Matrix: "setup"}, nil, `no matrix named "setup"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := SelectCommands(commands, test.selector)
			if test.err != "" {
				if err == nil || !strings.Contains(err.Error(), test.err) {
					t.Fatalf("SelectCommands() error = %v, want %q", err, test.err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, test.want) {
				t.Fatalf("SelectCommands() = %v, %v; want %v", got, err, test.want)
			}
		})
	}
}

// TestSelectCommandsInNamesWhere checks that a missing job ID's error names
// where the commands came from.
func TestSelectCommandsInNamesWhere(t *testing.T) {
	commands := []QueuedCommand{{ID: "a", Name: "prep"}}
	_, err := SelectCommandsIn(commands, CommandSelector{IDs: []string{"prep"}}, `the queue of project "p"`)
	want := `job ID "prep" not found in the queue of project "p"; "prep" is a job name`
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("SelectCommandsIn() error = %v, want prefix %q", err, want)
	}
}
