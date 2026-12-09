package model

import (
	"slices"
	"strings"
	"testing"
)

// testMatrix expands a matrix into its member commands, as add does.
func testMatrix(t *testing.T, name string, array *ArraySpec, dimensions []MatrixDimension, exclusions []MatrixExclusion, edit func(*QueuedCommand)) []QueuedCommand {
	t.Helper()
	combinations, normalized, err := ExpandMatrixWithExclusions(dimensions, exclusions)
	if err != nil {
		t.Fatal(err)
	}
	commands := make([]QueuedCommand, 0, len(combinations))
	for index, values := range combinations {
		command := QueuedCommand{
			ID: name + "-id-" + string(rune('a'+index)), Command: []string{"true"}, Name: MatrixJobName(name, values), Array: array,
			Environment: MatrixEnvironment(nil, values),
			Matrix:      &MatrixSpec{GroupID: name + "-group", Dimensions: dimensions, Values: values, Exclusions: normalized, BaseName: name},
		}
		if edit != nil {
			edit(&command)
		}
		commands = append(commands, command)
	}
	return commands
}

func dependenciesByName(jobs []JobSpec) map[string][]string {
	byName := make(map[string][]string)
	for _, job := range jobs {
		byName[job.Name] = append(append([]string(nil), job.DependsOn...), prefixed("finished:", job.DependsOnFinished)...)
	}
	return byName
}

func prefixed(prefix string, names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, prefix+name)
	}
	return out
}

func TestTaskDependenciesMatchCounterparts(t *testing.T) {
	sparse := &ArraySpec{First: 1, Last: 4, Tasks: []int{1, 3, 4}}
	lr := []MatrixDimension{{Name: "lr", Values: []string{"0.1", "0.01"}}}
	lrSeed := []MatrixDimension{{Name: "lr", Values: []string{"0.1", "0.01"}}, {Name: "seed", Values: []string{"1", "2"}}}
	for _, tc := range []struct {
		name     string
		commands []QueuedCommand
		want     map[string][]string
	}{
		{
			name: "array to array",
			commands: []QueuedCommand{
				{ID: "g", Name: "gss", Command: []string{"true"}, Array: sparse},
				{ID: "a", Name: "asr", Command: []string{"true"}, Array: sparse, DependsOnTask: []string{"gss"}, DependsOn: []string{"prep"}},
				{ID: "p", Name: "prep", Command: []string{"true"}},
			},
			want: map[string][]string{"asr[1]": {"prep", "gss[1]"}, "asr[3]": {"prep", "gss[3]"}, "asr[4]": {"prep", "gss[4]"}},
		},
		{
			name: "matrix to matrix on a subset of keys, finished",
			commands: append(testMatrix(t, "train", nil, lrSeed, nil, nil),
				testMatrix(t, "eval", nil, lr, nil, func(c *QueuedCommand) { c.DependsOnTaskFinished = []string{"train"} })...),
			want: map[string][]string{
				"eval-lr0.1":  {"finished:train-lr0.1-seed1", "finished:train-lr0.1-seed2"},
				"eval-lr0.01": {"finished:train-lr0.01-seed1", "finished:train-lr0.01-seed2"},
			},
		},
		{
			name: "matrix of arrays",
			commands: append(testMatrix(t, "train", &ArraySpec{First: 0, Last: 1}, lr, nil, nil),
				testMatrix(t, "eval", &ArraySpec{First: 0, Last: 1}, lr, nil, func(c *QueuedCommand) { c.DependsOnTask = []string{"train"} })...),
			want: map[string][]string{
				"eval-lr0.1[0]": {"train-lr0.1[0]"}, "eval-lr0.1[1]": {"train-lr0.1[1]"},
				"eval-lr0.01[0]": {"train-lr0.01[0]"}, "eval-lr0.01[1]": {"train-lr0.01[1]"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateQueueDependencies(tc.commands); err != nil {
				t.Fatal(err)
			}
			got := dependenciesByName(QueueToJobs(tc.commands))
			for name, want := range tc.want {
				if !slices.Equal(got[name], want) {
					t.Errorf("%s depends on %v, want %v", name, got[name], want)
				}
			}
			declared := DeclaredDependencies(tc.commands, ",")
			found := false
			for _, text := range declared {
				found = found || strings.Contains(text, "task:")
			}
			if !found {
				t.Errorf("declared dependencies %v do not name the task dependency", declared)
			}
		})
	}
}

func TestTaskDependenciesRejectWhatDoesNotMatch(t *testing.T) {
	lr := []MatrixDimension{{Name: "lr", Values: []string{"0.1", "0.01"}}}
	seed := []MatrixDimension{{Name: "seed", Values: []string{"1", "2"}}}
	lrSeed := []MatrixDimension{{Name: "lr", Values: []string{"0.1", "0.01"}}, {Name: "seed", Values: []string{"1"}}}
	depends := func(c *QueuedCommand) { c.DependsOnTask = []string{"train"} }
	array := func(first, last int) *ArraySpec { return &ArraySpec{First: first, Last: last} }
	for _, tc := range []struct {
		name     string
		commands []QueuedCommand
		want     string
	}{
		{"plain prerequisite", []QueuedCommand{
			{ID: "t", Name: "train", Command: []string{"true"}},
			{ID: "e", Name: "eval", Command: []string{"true"}, Array: array(0, 1), DependsOnTask: []string{"train"}},
		}, "single job"},
		{"plain dependent", []QueuedCommand{
			{ID: "t", Name: "train", Command: []string{"true"}, Array: array(0, 1)},
			{ID: "e", Name: "eval", Command: []string{"true"}, DependsOnTask: []string{"train"}},
		}, "not an array"},
		{"different task IDs", []QueuedCommand{
			{ID: "t", Name: "train", Command: []string{"true"}, Array: array(0, 1)},
			{ID: "e", Name: "eval", Command: []string{"true"}, Array: array(0, 2), DependsOnTask: []string{"train"}},
		}, "different array task IDs"},
		{"stage", []QueuedCommand{
			{ID: "t", Name: "t1", Stage: "train", Command: []string{"true"}},
			{ID: "e", Name: "eval", Command: []string{"true"}, Array: array(0, 1), DependsOnTask: []string{"train"}},
		}, "stage"},
		{"unknown", []QueuedCommand{
			{ID: "e", Name: "eval", Command: []string{"true"}, Array: array(0, 1), DependsOnTask: []string{"train"}},
		}, "unknown job"},
		{"no shared key", append(testMatrix(t, "train", nil, lr, nil, nil), testMatrix(t, "eval", nil, seed, nil, depends)...), "share no matrix key"},
		{"member without counterpart", append(
			testMatrix(t, "train", nil, lrSeed, []MatrixExclusion{{Values: []MatrixValue{{Name: "lr", Value: "0.01"}, {Name: "seed", Value: "1"}}}}, nil),
			testMatrix(t, "eval", nil, lr, nil, depends)...), "has no member"},
		{"array and matrix", append(testMatrix(t, "train", nil, lr, nil, nil),
			QueuedCommand{ID: "e", Name: "eval", Command: []string{"true"}, Array: array(0, 1), DependsOnTask: []string{"train"}}), "is a matrix"},
		{"matrix of arrays and matrix", append(testMatrix(t, "train", nil, lr, nil, nil), testMatrix(t, "eval", array(0, 1), lr, nil, depends)...), "array tasks"},
		{"both kinds", []QueuedCommand{
			{ID: "t", Name: "train", Command: []string{"true"}, Array: array(0, 1)},
			{ID: "e", Name: "eval", Command: []string{"true"}, Array: array(0, 1), DependsOnTask: []string{"train"}, DependsOn: []string{"train"}},
		}, "both as a task dependency and as a whole-job dependency"},
		{"itself", []QueuedCommand{
			{ID: "t", Name: "train", Command: []string{"true"}, Array: array(0, 1), DependsOnTask: []string{"train"}},
		}, "its own tasks"},
		{"cycle", []QueuedCommand{
			{ID: "t", Name: "train", Command: []string{"true"}, Array: array(0, 1), DependsOnTask: []string{"eval"}},
			{ID: "e", Name: "eval", Command: []string{"true"}, Array: array(0, 1), DependsOnTask: []string{"train"}},
		}, "cycle"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateQueueDependencies(tc.commands)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want one containing %q", err, tc.want)
			}
			for _, job := range QueueToJobs(tc.commands) {
				if len(job.DependsOn) == 0 && job.Name != "train" && !strings.HasPrefix(job.Name, "train") && job.Name != "t1" {
					t.Errorf("job %s has no dependency: an unmatched task dependency must not let it run unordered", job.Name)
				}
			}
		})
	}
}

func TestTaskDependenciesAcceptUnknownNamesOnAdd(t *testing.T) {
	commands := []QueuedCommand{{ID: "e", Name: "eval", Command: []string{"true"}, Array: &ArraySpec{First: 0, Last: 1}, DependsOnTask: []string{"later"}}}
	if err := ValidateTaskDependencies(commands, true); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTaskDependencies(commands, false); err == nil {
		t.Fatal("an unknown name was accepted at run start")
	}
}
