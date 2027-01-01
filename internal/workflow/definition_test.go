package workflow

import (
	"reflect"
	"strings"
	"testing"
)

const nightly = `# mine
version: 2
directory: /work # where

triggers:
  # at night
  - schedule: {at: "02:00"} # quiet hours

jobs:
  # the evaluation
  - name: eval
    command: [python, eval.py]
    env:
      EPOCHS: "20"
    matrix:
      SEED: [1, 2]
`

// A definition has a manifest's jobs, and names what it cannot take.
func TestDecodeDefinition(t *testing.T) {
	definition, err := DecodeDefinition([]byte(nightly))
	if err != nil {
		t.Fatal(err)
	}
	if definition.Directory != "/work" || definition.Triggers[0].Schedule.At != "02:00" || definition.Jobs[0].Environment[0] != "EPOCHS=20" {
		t.Errorf("definition = %+v", definition)
	}
	plain, err := Decode(strings.NewReader("version: 1\n"+nightly[strings.Index(nightly, "jobs:"):]), "yaml")
	if err != nil || !reflect.DeepEqual(plain, definition.Manifest()) {
		t.Errorf("Manifest() = %+v, want %+v (%v)", definition.Manifest(), plain, err)
	}
	encoded, err := EncodeDefinition(definition, "# head\n")
	if err != nil || !strings.HasPrefix(string(encoded), "# head\nversion: 2\n") {
		t.Fatalf("EncodeDefinition = %s, %v", encoded, err)
	}
	if again, err := DecodeDefinition(encoded); err != nil || !reflect.DeepEqual(again, definition) {
		t.Errorf("written and read = %+v, %v", again, err)
	}

	schedule := `- schedule: {at: "02:00"} # quiet hours`
	for want, change := range map[string][2]string{
		"needs version: 2":               {"version: 2", "version: 1"},
		`unknown trigger "run_finished"`: {schedule, "- run_finished: {project: a}"},
		"2 triggers are given":           {schedule, schedule + "\n  - schedule: {interval: 6h}"},
		"one key, its kind":              {schedule, "- {}"},
		"needs at or interval":           {schedule, "- schedule:"},
		"field cron not found":           {`{at: "02:00"}`, `{cron: "* * * * *"}`},
		"triggers must be a list":        {"triggers:\n  # at night\n  " + schedule, "triggers: []"},
		"workflows is reserved":          {"jobs:", "workflows: {}\njobs:"},
		"field extra not found":          {"jobs:", "extra: 1\njobs:"},
		"absolute path":                  {"/work", "work"},
		"jobs is missing":                {nightly[strings.Index(nightly, "jobs:"):], ""},
	} {
		changed := strings.Replace(nightly, change[0], change[1], 1)
		if changed == nightly {
			t.Fatalf("%s: nothing to change", want)
		}
		if _, err := DecodeDefinition([]byte(changed)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("DecodeDefinition = %v, want %q", err, want)
		}
	}
	waiting, err := DecodeDefinition([]byte(nightly[:strings.Index(nightly, "jobs:")] + "jobs: []\n"))
	if err != nil || len(waiting.Jobs) != 0 {
		t.Errorf("a definition without jobs yet = %+v, %v", waiting, err)
	}
	for _, empty := range []string{"", "[]", "text"} {
		if _, err := DecodeDefinition([]byte(empty)); err == nil {
			t.Errorf("DecodeDefinition(%q) succeeded", empty)
		}
	}
}

// A manifest's reader does not drop triggers.
func TestDecodeRefusesADefinition(t *testing.T) {
	for format, data := range map[string]string{
		"yaml": nightly,
		"json": `{"version":1,"triggers":[],"jobs":[{"command":["true"]}]}`,
		"toml": "version = 2\n[[jobs]]\ncommand = [\"true\"]\n",
	} {
		if _, err := Decode(strings.NewReader(data), format); err == nil || !strings.Contains(err.Error(), "this is a workflow definition") {
			t.Errorf("Decode %s = %v", format, err)
		}
	}
}

// A schedule to run once is written and read as such, and made another.
func TestSetScheduleOnce(t *testing.T) {
	once, err := SetSchedule([]byte(nightly), Schedule{At: "03:00", Once: true})
	if err != nil {
		t.Fatal(err)
	}
	definition, err := DecodeDefinition(once)
	if err != nil || *definition.Triggers[0].Schedule != (Schedule{At: "03:00", Once: true}) || !strings.Contains(string(once), "# quiet hours") {
		t.Errorf("once = %+v, %v in\n%s", definition, err, once)
	}
	daily, err := SetSchedule(once, Schedule{At: "03:00"})
	if err != nil || strings.Contains(string(daily), "once") {
		t.Errorf("daily again = %v\n%s", err, daily)
	}
}

// Another time changes nothing else, comments included.
func TestSetSchedule(t *testing.T) {
	data := []byte(nightly)
	for _, step := range []struct {
		schedule Schedule
		want     string
	}{
		{Schedule{At: "03:30"}, `- schedule: {at: "03:30"} # quiet hours`},
		{Schedule{Interval: "6h"}, `- schedule: {interval: "6h"} # quiet hours`},
	} {
		changed, err := SetSchedule(data, step.schedule)
		if err != nil {
			t.Fatal(err)
		}
		want := strings.ReplaceAll(strings.Replace(nightly, `- schedule: {at: "02:00"} # quiet hours`, step.want, 1), "\n\n", "\n")
		if string(changed) != want {
			t.Errorf("SetSchedule(%+v) =\n%s\nwant\n%s", step.schedule, changed, want)
		}
	}
	block := strings.Replace(nightly, `{at: "02:00"} # quiet hours`, "\n      # off peak\n      at: 02:00 # why", 1)
	changed, err := SetSchedule([]byte(block), Schedule{At: "04:00"})
	if err != nil || !strings.Contains(string(changed), "# off peak") || !strings.Contains(string(changed), `at: "04:00" # why`) {
		t.Errorf("SetSchedule of a block =\n%s\n%v", changed, err)
	}
}
