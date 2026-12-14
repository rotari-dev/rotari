package workflow

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestDecodeFormatsCompileEquivalentQueues(t *testing.T) {
	inputs := map[string]string{
		"yaml": "version: 1\njobs:\n  - name: train\n    command: [echo, hello]\n    env:\n      BASE: yes\n    output: [logs/out-a, logs/out-b]\n    error: [logs/err]\n    artifacts: [results/, \"out/$SEED.csv\"]\n    log_mode: separate\n    open_mode: truncate\n    array: \"1,3\"\n    matrix: [\"SEED=1,2\"]\n",
		"json": `{"version":1,"jobs":[{"name":"train","command":["echo","hello"],"environment":["BASE=yes"],"output":["logs/out-a","logs/out-b"],"error":["logs/err"],"artifacts":["results/","out/$SEED.csv"],"log_mode":"separate","open_mode":"truncate","array":"1,3","matrix":["SEED=1,2"]}]}`,
		"toml": "version = 1\n[[jobs]]\nname = \"train\"\ncommand = [\"echo\", \"hello\"]\nenvironment = [\"BASE=yes\"]\noutput = [\"logs/out-a\", \"logs/out-b\"]\nerror = [\"logs/err\"]\nartifacts = [\"results/\", \"out/$SEED.csv\"]\nlog_mode = \"separate\"\nopen_mode = \"truncate\"\narray = \"1,3\"\nmatrix = [\"SEED=1,2\"]\n",
	}
	var want *model.Queue
	for format, input := range inputs {
		queue := compileFormatFixture(t, format, input)
		if want == nil {
			want = &queue
		} else if !reflect.DeepEqual(queue, *want) {
			t.Fatalf("Compile(%s) = %#v, want %#v", format, queue, *want)
		}
		if len(queue.Commands) != 2 || queue.Commands[0].Name != "train-SEED1" || queue.Commands[1].Name != "train-SEED2" {
			t.Fatalf("Compile(%s) commands = %#v", format, queue.Commands)
		}
		if queue.Commands[0].Matrix == nil || queue.Commands[0].Matrix.GroupID != queue.Commands[1].Matrix.GroupID {
			t.Fatalf("Compile(%s) matrix provenance = %#v", format, queue.Commands)
		}
		if queue.Commands[0].Array == nil || !reflect.DeepEqual(queue.Commands[0].Array.Tasks, []int{1, 3}) {
			t.Fatalf("Compile(%s) array = %#v", format, queue.Commands[0].Array)
		}
		if !reflect.DeepEqual(queue.Commands[1].Artifacts, []string{"results/", "out/$SEED.csv"}) {
			t.Fatalf("Compile(%s) artifacts = %#v", format, queue.Commands[1].Artifacts)
		}
		if !reflect.DeepEqual(queue.Commands[0].Output, []string{"logs/out-a", "logs/out-b"}) || !reflect.DeepEqual(queue.Commands[0].Error, []string{"logs/err"}) || queue.Commands[0].LogMode != model.LogModeSeparate || queue.Commands[0].OpenMode != model.OpenModeTruncate {
			t.Fatalf("Compile(%s) log settings = %#v", format, queue.Commands[0])
		}
	}
}

func TestDecodeFormatsCompileAndExportMatrixExclusions(t *testing.T) {
	inputs := map[string]string{
		"yaml": `version: 1
jobs:
  - name: train
    command: [train]
    matrix:
      SEED: [1, 2]
      MODEL: [small, large]
    matrix_exclude:
      - MODEL: large
        SEED: 2
`,
		"json": `{"version":1,"jobs":[{"name":"train","command":["train"],"matrix":["SEED=1,2","MODEL=small,large"],"matrix_exclude":[{"MODEL":"large","SEED":"2"}]}]}`,
		"toml": `version = 1
[[jobs]]
name = "train"
command = ["train"]
matrix = ["SEED=1,2", "MODEL=small,large"]
matrix_exclude = [{ MODEL = "large", SEED = "2" }]
`,
	}
	wantNames := []string{"train-SEED1-MODELsmall", "train-SEED1-MODELlarge", "train-SEED2-MODELsmall"}
	for format, input := range inputs {
		t.Run(format, func(t *testing.T) {
			manifest, err := Decode(strings.NewReader(input), format)
			if err != nil {
				t.Fatalf("Decode(%s): %v", format, err)
			}
			queue, err := Compile(manifest, sequentialIDs())
			if err != nil {
				t.Fatalf("Compile(%s): %v", format, err)
			}
			if len(queue.Commands) != len(wantNames) {
				t.Fatalf("Compile(%s) commands = %d, want %d", format, len(queue.Commands), len(wantNames))
			}
			for index, want := range wantNames {
				if queue.Commands[index].Name != want {
					t.Errorf("command %d name = %q, want %q", index, queue.Commands[index].Name, want)
				}
			}
			wantExclusions := []model.MatrixExclusion{{Values: []model.MatrixValue{{Name: "SEED", Value: "2"}, {Name: "MODEL", Value: "large"}}}}
			if !reflect.DeepEqual(queue.Commands[0].Matrix.Exclusions, wantExclusions) {
				t.Fatalf("exclusions = %#v, want %#v", queue.Commands[0].Matrix.Exclusions, wantExclusions)
			}
			exported, err := FromQueue(queue)
			if err != nil {
				t.Fatalf("FromQueue: %v", err)
			}
			if !reflect.DeepEqual(exported, manifest) {
				t.Fatalf("FromQueue = %#v, want %#v", exported, manifest)
			}
			data, err := Encode(exported, format)
			if err != nil {
				t.Fatalf("Encode(%s): %v", format, err)
			}
			decoded, err := Decode(strings.NewReader(string(data)), format)
			if err != nil {
				t.Fatalf("Decode(exported %s): %v\n%s", format, err, data)
			}
			if !reflect.DeepEqual(decoded, manifest) {
				t.Fatalf("round trip %s = %#v, want %#v", format, decoded, manifest)
			}
		})
	}
}

func TestDecodeYAMLEnvironmentMappingAndLegacySequence(t *testing.T) {
	inputs := []string{
		"version: 1\njobs:\n  - command: [true]\n    environment:\n      EPOCHS: 20\n      DATA_ROOT: ./data\n",
		"version: 1\njobs:\n  - command: [true]\n    env:\n      EPOCHS: 20\n      DATA_ROOT: ./data\n",
		"version: 1\njobs:\n  - command: [true]\n    environment: [EPOCHS=20, DATA_ROOT=./data]\n",
		"version: 1\njobs:\n  - command: [true]\n    env: [EPOCHS=20, DATA_ROOT=./data]\n",
	}
	for _, input := range inputs {
		manifest, err := Decode(strings.NewReader(input), "yaml")
		if err != nil {
			t.Fatalf("Decode(yaml): %v", err)
		}
		if got, want := manifest.Jobs[0].Environment, []string{"EPOCHS=20", "DATA_ROOT=./data"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("Environment = %v, want %v", got, want)
		}
	}
}

func TestDecodeYAMLCommandStringifiesScalarArguments(t *testing.T) {
	input := "version: 1\njobs:\n  - command: [python, train.py, --lr, 0.1]\n"
	manifest, err := Decode(strings.NewReader(input), "yaml")
	if err != nil {
		t.Fatalf("Decode(yaml): %v", err)
	}
	if got, want := manifest.Jobs[0].Command, []string{"python", "train.py", "--lr", "0.1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Command = %v, want %v", got, want)
	}
}

func TestDecodeRejectsMalformedYAMLEnvironmentMapping(t *testing.T) {
	for _, environment := range []string{
		"EPOCHS: null",
		"EPOCHS: [20]",
		"EPOCHS: 20\n      EPOCHS: 30",
	} {
		input := "version: 1\njobs:\n  - command: [true]\n    environment:\n      " + environment + "\n"
		if _, err := Decode(strings.NewReader(input), "yaml"); err == nil {
			t.Errorf("Decode accepted malformed environment mapping %q", environment)
		}
	}
	for _, input := range []string{
		"version: 1\njobs:\n  - command: [true]\n    env: {EPOCHS: 20}\n    environment: [EPOCHS=20]\n",
		"version: 1\njobs:\n  - command: [true]\n    env: [EPOCHS=20]\n    environment: [EPOCHS=20]\n",
	} {
		if _, err := Decode(strings.NewReader(input), "yaml"); err == nil {
			t.Errorf("Decode accepted both env and environment fields:\n%s", input)
		}
	}
}

func TestDecodeYAMLMatrixMappingWithArray(t *testing.T) {
	input := `version: 1
jobs:
  - name: train
    command: [train]
    matrix:
      SEED: [1, 2]
      MODEL: [small, large]
    array: 1-10
`
	queue := compileFormatFixture(t, "yaml", input)
	if len(queue.Commands) != 4 {
		t.Fatalf("Compile(yaml) produced %d matrix jobs, want 4", len(queue.Commands))
	}
	if queue.Commands[0].Name != "train-SEED1-MODELsmall" || queue.Commands[3].Name != "train-SEED2-MODELlarge" {
		t.Fatalf("matrix order/names = %q ... %q", queue.Commands[0].Name, queue.Commands[3].Name)
	}
	if queue.Commands[0].Array == nil || queue.Commands[0].Array.First != 1 || queue.Commands[0].Array.Last != 10 {
		t.Fatalf("array = %#v, want tasks 1 through 10", queue.Commands[0].Array)
	}
}

func TestDecodeYAMLArrayListAndExecutorOptionsMapping(t *testing.T) {
	input := `version: 1
jobs:
  - command: [train]
    executor_options:
      --partition: gpu
      --gres: gpu:1
    env: ["EPOCHS=20", "DATA_ROOT=./data"]
    array: [1, 2, 4]
`
	queue := compileFormatFixture(t, "yaml", input)
	if len(queue.Commands) != 1 {
		t.Fatalf("Compile(yaml) produced %d commands, want 1", len(queue.Commands))
	}
	command := queue.Commands[0]
	if !reflect.DeepEqual(command.ExecutorOptions, []string{"--partition=gpu", "--gres=gpu:1"}) {
		t.Fatalf("executor options = %v", command.ExecutorOptions)
	}
	if !reflect.DeepEqual(command.Environment, []string{"EPOCHS=20", "DATA_ROOT=./data"}) {
		t.Fatalf("environment = %v", command.Environment)
	}
	if command.Array == nil || !reflect.DeepEqual(command.Array.Tasks, []int{1, 2, 4}) {
		t.Fatalf("array = %#v, want task list [1 2 4]", command.Array)
	}
}

func TestDecodeRejectsMalformedYAMLArrayAndExecutorOptionsMappings(t *testing.T) {
	inputs := []string{
		"version: 1\njobs:\n  - command: [true]\n    array: [1, null]\n",
		"version: 1\njobs:\n  - command: [true]\n    array: [[1, 2]]\n",
		"version: 1\njobs:\n  - command: [true]\n    executor_options:\n      --partition: null\n",
		"version: 1\njobs:\n  - command: [true]\n    executor_options:\n      --partition: [gpu]\n",
		"version: 1\njobs:\n  - command: [true]\n    executor_options:\n      --partition: gpu\n      --partition: cpu\n",
	}
	for _, input := range inputs {
		if _, err := Decode(strings.NewReader(input), "yaml"); err == nil {
			t.Errorf("Decode accepted malformed array or executor_options:\n%s", input)
		}
	}
}

func TestDecodeRejectsMalformedYAMLMatrixMapping(t *testing.T) {
	for _, matrix := range []string{
		"SEED: 1",
		"SEED: [1, null]",
		"SEED: [[1, 2]]",
		"SEED: ['a,b']",
	} {
		input := "version: 1\njobs:\n  - command: [true]\n    matrix:\n      " + matrix + "\n"
		if _, err := Decode(strings.NewReader(input), "yaml"); err == nil {
			t.Errorf("Decode accepted malformed matrix mapping %q", matrix)
		}
	}
}

func TestDecodeRejectsMalformedYAMLMatrixExclusions(t *testing.T) {
	for _, exclusion := range []string{
		"- SEED: null",
		"- SEED: [2]",
		"- SEED: 1\n      SEED: 2",
		"- 2",
	} {
		input := "version: 1\njobs:\n  - command: [true]\n    matrix:\n      SEED: [1, 2]\n    matrix_exclude:\n      " + exclusion + "\n"
		if _, err := Decode(strings.NewReader(input), "yaml"); err == nil {
			t.Errorf("Decode accepted malformed matrix_exclude %q", exclusion)
		}
	}
}

// A repeated dimension in one rule is rejected in every format, as YAML and
// the CLI do, rather than keeping only the last value.
func TestDecodeRejectsRepeatedMatrixExclusionDimension(t *testing.T) {
	for format, input := range map[string]string{
		"json": `{"version":1,"jobs":[{"command":["true"],"matrix":["SEED=1,2","MODEL=small,large"],"matrix_exclude":[{"SEED":"2","SEED":"1"}]}]}`,
		"yaml": "version: 1\njobs:\n  - command: [true]\n    matrix: [\"SEED=1,2\", \"MODEL=small,large\"]\n    matrix_exclude:\n      - {SEED: 2, SEED: 1}\n",
		"toml": "version = 1\n[[jobs]]\ncommand = [\"true\"]\nmatrix = [\"SEED=1,2\", \"MODEL=small,large\"]\nmatrix_exclude = [{ SEED = \"2\", SEED = \"1\" }]\n",
	} {
		_, err := Decode(strings.NewReader(input), format)
		if err == nil || !strings.Contains(err.Error(), "SEED") {
			t.Errorf("%s: Decode error = %v, want a repeated SEED error", format, err)
		}
	}
}

func compileFormatFixture(t *testing.T, format, input string) model.Queue {
	t.Helper()
	manifest, err := Decode(strings.NewReader(input), format)
	if err != nil {
		t.Fatalf("Decode(%s): %v", format, err)
	}
	next := 0
	queue, err := Compile(manifest, func() string {
		next++
		return fmt.Sprintf("job-%d", next)
	})
	if err != nil {
		t.Fatalf("Compile(%s): %v", format, err)
	}
	return queue
}

func TestCompileExpandsDependencyOnMatrixName(t *testing.T) {
	manifest := Manifest{Version: 1, Jobs: []Job{
		{Name: "train", Command: []string{"train"}, Matrix: []string{"SEED=1,2"}},
		{Name: "evaluate", Command: []string{"evaluate"}, DependsOn: []string{"train"}},
	}}
	next := 0
	queue, err := Compile(manifest, func() string {
		next++
		return fmt.Sprintf("job-%d", next)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(queue.Commands) != 3 {
		t.Fatalf("commands = %d, want 3", len(queue.Commands))
	}
}

func TestDecodeRejectsUnknownFields(t *testing.T) {
	inputs := map[string]string{
		"yaml": "version: 1\nunknown: true\njobs:\n  - command: [true]\n",
		"json": `{"version":1,"unknown":true,"jobs":[{"command":["true"]}]}`,
		"toml": "version = 1\nunknown = true\n[[jobs]]\ncommand = [\"true\"]\n",
	}
	for format, input := range inputs {
		if _, err := Decode(strings.NewReader(input), format); err == nil {
			t.Errorf("Decode(%s) accepted an unknown field", format)
		}
	}
}

func TestDecodeRejectsYAMLAliasesAndMergeKeys(t *testing.T) {
	for _, input := range []string{
		"version: 1\njobs:\n  - &job\n    command: [true]\n  - *job\n",
		"version: 1\nbase: &base\n  command: [true]\njobs:\n  - <<: *base\n",
	} {
		if _, err := Decode(strings.NewReader(input), "yaml"); err == nil {
			t.Fatal("Decode accepted a YAML alias or merge key")
		}
	}
}

func TestCompileRejectsInvalidManifestValues(t *testing.T) {
	tests := []struct {
		name     string
		manifest Manifest
	}{
		{name: "version", manifest: Manifest{Version: 2, Jobs: []Job{{Command: []string{"true"}}}}},
		{name: "empty jobs", manifest: Manifest{Version: 1}},
		{name: "empty command", manifest: Manifest{Version: 1, Jobs: []Job{{Name: "job"}}}},
		{name: "duplicate names", manifest: Manifest{Version: 1, Jobs: []Job{{Name: "job", Command: []string{"true"}}, {Name: "job", Command: []string{"true"}}}}},
		{name: "array", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, Array: "3-1"}}}},
		{name: "matrix", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, Matrix: []string{"SEED=1", "SEED=2"}}}}},
		{name: "tags for excluded member", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, Matrix: []string{"SEED=1,2"}, MatrixExclude: []map[string]string{{"SEED": "2"}}, MatrixTags: map[string]map[string]string{"SEED=2": {"idea": "other"}}}}}},
		{name: "invalid member tags", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, Matrix: []string{"SEED=1"}, MatrixTags: map[string]map[string]string{"SEED=1": {"idea": ""}}}}}},
		{name: "negative gpus", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, GPUs: intPointer(-1)}}}},
		{name: "zero cpus", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, CPUs: intPointer(0)}}}},
		{name: "cpus above maximum", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, CPUs: intPointer(model.MaxCPUs + 1)}}}},
		{name: "gpus for excluded member", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, Matrix: []string{"SEED=1,2"}, MatrixExclude: []map[string]string{{"SEED": "2"}}, MatrixGPUs: map[string]int{"SEED=2": 1}}}}},
		{name: "gpus without matrix", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, MatrixGPUs: map[string]int{"SEED=1": 1}}}}},
		{name: "invalid member gpus", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, Matrix: []string{"SEED=1"}, MatrixGPUs: map[string]int{"SEED=1": model.MaxGPUs + 1}}}}},
		{name: "cpus for excluded member", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, Matrix: []string{"SEED=1,2"}, MatrixExclude: []map[string]string{{"SEED": "2"}}, MatrixCPUs: map[string]int{"SEED=2": 1}}}}},
		{name: "cpus without matrix", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, MatrixCPUs: map[string]int{"SEED=1": 1}}}}},
		{name: "invalid member cpus", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, Matrix: []string{"SEED=1"}, MatrixCPUs: map[string]int{"SEED=1": model.MaxCPUs + 1}}}}},
		{name: "environment", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, Environment: []string{"INVALID"}}}}},
		{name: "status", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, Status: "running"}}}},
		{name: "status without source", manifest: Manifest{Version: 1, Jobs: []Job{{Command: []string{"true"}, Status: "success"}}}},
		{name: "instances on scalar", manifest: Manifest{Version: 1, Source: &Source{Project: "demo", RunIDs: []string{"run"}}, Jobs: []Job{{Command: []string{"true"}, Instances: []Instance{{Status: "failed"}}}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Compile(test.manifest, func() string { return "job" }); err == nil {
				t.Fatal("Compile accepted invalid manifest")
			}
		})
	}
}

func TestManifestRoundTripsFinishedDependencies(t *testing.T) {
	for format, input := range map[string]string{
		"yaml": "version: 1\njobs:\n  - name: sweep\n    command: [train]\n  - name: collect\n    command: [collect]\n    depends_on_finished: [sweep]\n    timeout: 90m\n    retry: 2\n    retry_delay: 30s\n",
		"toml": "version = 1\n[[jobs]]\nname = \"sweep\"\ncommand = [\"train\"]\n[[jobs]]\nname = \"collect\"\ncommand = [\"collect\"]\ndepends_on_finished = [\"sweep\"]\ntimeout = \"90m\"\nretry = 2\nretry_delay = \"30s\"\n",
	} {
		queue := compileFormatFixture(t, format, input)
		if got := queue.Commands[1].DependsOnFinished; !reflect.DeepEqual(got, []string{"sweep"}) {
			t.Fatalf("Compile(%s) depends_on_finished = %v, want [sweep]", format, got)
		}
		manifest, err := FromQueue(queue)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := Encode(manifest, format)
		if err != nil {
			t.Fatal(err)
		}
		if queue.Commands[1].Retry == nil || *queue.Commands[1].Retry != 2 || queue.Commands[1].RetryDelay != "30s" || !strings.Contains(string(encoded), "retry_delay") {
			t.Fatalf("%s retry = %v, encoded:\n%s", format, queue.Commands[1].Retry, encoded)
		}
		if queue.Commands[1].Timeout != "90m" || !strings.Contains(string(encoded), "timeout") {
			t.Fatalf("%s timeout = %q, encoded:\n%s", format, queue.Commands[1].Timeout, encoded)
		}
		if !strings.Contains(string(encoded), "depends_on_finished") {
			t.Fatalf("Encode(%s) dropped depends_on_finished:\n%s", format, encoded)
		}
		if again := compileFormatFixture(t, format, string(encoded)); !EquivalentCommand(again.Commands[1], queue.Commands[1]) {
			t.Fatalf("round trip changed collect: %#v, want %#v", again.Commands[1], queue.Commands[1])
		}
	}
}

func TestManifestKeepsDeclaredArtifacts(t *testing.T) {
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "a", Name: "train", Command: []string{"train"}, Artifacts: []string{"results/", "out/$LR.csv"}}}}
	manifest, err := FromQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(manifest.Jobs[0].Artifacts, []string{"results/", "out/$LR.csv"}) {
		t.Fatalf("exported artifacts = %#v", manifest.Jobs[0].Artifacts)
	}
	if EquivalentCommand(queue.Commands[0], model.QueuedCommand{ID: "a", Name: "train", Command: []string{"train"}}) {
		t.Fatal("commands with different declared artifacts compare equivalent")
	}
	invalid := compileFormatError(t, "yaml", "version: 1\njobs:\n  - name: bad\n    command: [x]\n    artifacts: [a.csv, ./a.csv]\n")
	if invalid == nil || !strings.Contains(invalid.Error(), "declared twice") {
		t.Fatalf("duplicate artifacts error = %v", invalid)
	}
}

// compileFormatError decodes and compiles input and returns the first error.
func compileFormatError(t *testing.T, format, input string) error {
	t.Helper()
	manifest, err := Decode(strings.NewReader(input), format)
	if err != nil {
		return err
	}
	_, err = Compile(manifest, func() string { return "job" })
	return err
}

func TestArrayConcurrencyRoundTripsThroughManifests(t *testing.T) {
	queue := compileFormatFixture(t, "yaml", "version: 1\njobs:\n  - name: gss\n    command: [./gss.sh]\n    array: \"0-149\"\n    array_concurrency: 25\n")
	if len(queue.Commands) != 1 || queue.Commands[0].ArrayConcurrency != 25 {
		t.Fatalf("compiled queue = %#v, want array_concurrency 25", queue.Commands)
	}
	manifest, err := FromQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Jobs[0].ArrayConcurrency != 25 {
		t.Fatalf("exported job = %#v, want array_concurrency 25", manifest.Jobs[0])
	}
	for _, input := range []string{
		"version: 1\njobs:\n  - name: merge\n    command: [./merge.sh]\n    array_concurrency: 2\n",
		"version: 1\njobs:\n  - name: gss\n    command: [./gss.sh]\n    array: \"0-3\"\n    array_concurrency: -1\n",
	} {
		decoded, err := Decode(strings.NewReader(input), "yaml")
		if err == nil {
			_, err = Compile(decoded, func() string { return "id" })
		}
		if err == nil || !strings.Contains(err.Error(), "array_concurrency") {
			t.Fatalf("manifest %q error = %v, want an array_concurrency refusal", input, err)
		}
	}
}

func TestRetryConditionsRoundTripThroughManifests(t *testing.T) {
	queue := compileFormatFixture(t, "yaml", "version: 1\njobs:\n  - name: asr\n    command: [./asr.sh]\n    retry: 2\n    retry_on: [\"kind:signal\", \"exit: 2, 5\"]\n    no_retry_on: [\"exit:3\"]\n")
	if len(queue.Commands) != 1 || !reflect.DeepEqual(queue.Commands[0].RetryOn, []string{"kind:signal", "exit:2,5"}) || !reflect.DeepEqual(queue.Commands[0].NoRetryOn, []string{"exit:3"}) {
		t.Fatalf("compiled queue = %#v, want canonical retry conditions", queue.Commands)
	}
	manifest, err := FromQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(manifest.Jobs[0].RetryOn, []string{"kind:signal", "exit:2,5"}) || !reflect.DeepEqual(manifest.Jobs[0].NoRetryOn, []string{"exit:3"}) {
		t.Fatalf("exported job = %#v, want the retry conditions", manifest.Jobs[0])
	}
	for _, input := range []string{
		"version: 1\njobs:\n  - name: asr\n    command: [./asr.sh]\n    retry_on: [\"kind:bogus\"]\n",
		"version: 1\njobs:\n  - name: asr\n    command: [./asr.sh]\n    no_retry_on: [\"exit\"]\n",
	} {
		decoded, err := Decode(strings.NewReader(input), "yaml")
		if err == nil {
			_, err = Compile(decoded, func() string { return "id" })
		}
		if err == nil || !strings.Contains(err.Error(), "retry-on") {
			t.Fatalf("manifest %q error = %v, want a retry condition refusal", input, err)
		}
	}
}

func TestManifestRoundTripsTaskDependencies(t *testing.T) {
	input := "version: 1\njobs:\n  - name: gss\n    command: [gss]\n    array: 0-1\n  - name: asr\n    command: [asr]\n    array: 0-1\n    depends_on_task: [gss]\n  - name: train\n    command: [train]\n    matrix: [\"lr=a,b\"]\n  - name: eval\n    command: [eval]\n    matrix: [\"lr=a,b\"]\n    depends_on_task_finished: [train]\n"
	queue := compileFormatFixture(t, "yaml", input)
	if got := queue.Commands[1].DependsOnTask; !reflect.DeepEqual(got, []string{"gss"}) {
		t.Fatalf("depends_on_task = %v, want [gss]", got)
	}
	manifest, err := FromQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := Encode(manifest, "yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "depends_on_task:") || !strings.Contains(string(encoded), "depends_on_task_finished:") {
		t.Fatalf("Encode dropped task dependencies:\n%s", encoded)
	}
	again := compileFormatFixture(t, "yaml", string(encoded))
	for index := range queue.Commands {
		if !EquivalentCommand(again.Commands[index], queue.Commands[index]) {
			t.Fatalf("round trip changed %s: %#v, want %#v", queue.Commands[index].Name, again.Commands[index], queue.Commands[index])
		}
	}
	bad := "version: 1\njobs:\n  - name: gss\n    command: [gss]\n  - name: asr\n    command: [asr]\n    array: 0-1\n    depends_on_task: [gss]\n"
	decoded, err := Decode(strings.NewReader(bad), "yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compile(decoded, func() string { return fmt.Sprintf("id-%d", len(bad)) }); err == nil || !strings.Contains(err.Error(), "single job") {
		t.Fatalf("Compile accepted a task dependency on a single job: %v", err)
	}
}

func TestManifestRoundTripsTags(t *testing.T) {
	queue := compileFormatFixture(t, "yaml", "version: 1\njobs:\n  - name: train\n    command: [train]\n    tags:\n      idea: I-14\n      seed: \"3\"\n")
	want := map[string]string{"idea": "I-14", "seed": "3"}
	if !reflect.DeepEqual(queue.Commands[0].Tags, want) {
		t.Fatalf("compiled tags = %v, want %v", queue.Commands[0].Tags, want)
	}

	manifest, err := FromQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(manifest.Jobs[0].Tags, want) {
		t.Fatalf("exported tags = %v, want %v", manifest.Jobs[0].Tags, want)
	}
	untagged := queue.Commands[0]
	untagged.Tags = nil
	if EquivalentCommand(queue.Commands[0], untagged) {
		t.Fatal("commands with different tags compare equivalent")
	}
	invalid := compileFormatError(t, "yaml", "version: 1\njobs:\n  - name: bad\n    command: [x]\n    tags:\n      \"a b\": x\n")
	if invalid == nil || !strings.Contains(invalid.Error(), "invalid tag") {
		t.Fatalf("invalid tag key error = %v", invalid)
	}
}

func TestMatrixTagsRoundTripAcrossFormats(t *testing.T) {
	queue := compileFormatFixture(t, "yaml", "version: 1\njobs:\n  - command: [train]\n    matrix: [\"SEED=1,2,3\", \"MODEL=x\"]\n    tags: {idea: base}\n")
	queue.Commands[1].Tags = nil
	queue.Commands[2].Tags = map[string]string{"idea": "other"}
	manifest, err := FromQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"json", "toml", "yaml"} {
		t.Run(format, func(t *testing.T) {
			encoded, err := Encode(manifest, format)
			if err != nil {
				t.Fatal(err)
			}
			again := compileFormatFixture(t, format, string(encoded))
			for i, want := range queue.Commands {
				if got := again.Commands[i]; !EquivalentCommand(got, want) {
					t.Errorf("member %v: got tags %v, want %v", want.Matrix.Values, got.Tags, want.Tags)
				}
			}
		})
	}
}

// A matrix whose members' GPU counts differ, one of them with none, keeps
// each member's count through every format, and one shared count stays the
// job's own.
func TestMatrixGPUsRoundTripAcrossFormats(t *testing.T) {
	queue := compileFormatFixture(t, "yaml", "version: 1\njobs:\n  - command: [train]\n    matrix: [\"SEED=1,2,3\"]\n    gpus: 2\n")
	for _, command := range queue.Commands {
		if command.GPUs == nil || *command.GPUs != 2 {
			t.Fatalf("compiled member %v gpus = %v, want 2", command.Matrix.Values, command.GPUs)
		}

	}
	shared, err := FromQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	if job := shared.Jobs[0]; job.GPUs == nil || *job.GPUs != 2 || job.MatrixGPUs != nil {
		t.Fatalf("shared count exported as gpus=%v matrix_gpus=%v, want gpus=2 only", job.GPUs, job.MatrixGPUs)
	}
	queue.Commands[1].GPUs = nil
	queue.Commands[2].GPUs = intPointer(0)
	manifest, err := FromQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"json", "toml", "yaml"} {
		t.Run(format, func(t *testing.T) {
			encoded, err := Encode(manifest, format)
			if err != nil {
				t.Fatal(err)
			}
			again := compileFormatFixture(t, format, string(encoded))
			for i, want := range queue.Commands {
				if got := again.Commands[i]; !EquivalentCommand(got, want) {
					t.Errorf("member %v: got gpus %v, want %v\n%s", want.Matrix.Values, model.FormatGPUs(got.GPUs), model.FormatGPUs(want.GPUs), encoded)
				}
			}
		})
	}
}

func TestMatrixCPUsRoundTripAcrossFormats(t *testing.T) {
	queue := compileFormatFixture(t, "yaml", "version: 1\njobs:\n  - command: [train]\n    matrix: [\"SEED=1,2,3\"]\n    cpus: 2\n")
	for _, command := range queue.Commands {
		if command.CPUs == nil || *command.CPUs != 2 {
			t.Fatalf("compiled member %v cpus = %v, want 2", command.Matrix.Values, command.CPUs)
		}
	}
	shared, err := FromQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	if job := shared.Jobs[0]; job.CPUs == nil || *job.CPUs != 2 || job.MatrixCPUs != nil {
		t.Fatalf("shared count exported as cpus=%v matrix_cpus=%v, want cpus=2 only", job.CPUs, job.MatrixCPUs)
	}
	queue.Commands[1].CPUs = nil
	queue.Commands[2].CPUs = intPointer(4)
	manifest, err := FromQueue(queue)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"json", "toml", "yaml"} {
		t.Run(format, func(t *testing.T) {
			encoded, err := Encode(manifest, format)
			if err != nil {
				t.Fatal(err)
			}
			again := compileFormatFixture(t, format, string(encoded))
			for i, want := range queue.Commands {
				if got := again.Commands[i]; !EquivalentCommand(got, want) {
					t.Errorf("member %v: got cpus %v, want %v\n%s", want.Matrix.Values, model.FormatCPUs(got.CPUs), model.FormatCPUs(want.CPUs), encoded)
				}
			}
		})
	}
}
