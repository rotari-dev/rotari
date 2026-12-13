package model

import (
	"strings"
	"testing"
)

func TestParseTag(t *testing.T) {
	for _, tc := range []struct {
		input, key, value string
		valid             bool
	}{
		{"idea= I-14 ", "idea", "I-14", true},
		{"a-b.c_1=x=y", "a-b.c_1", "x=y", true},
		{"=x", "", "", false},
		{"a b=x", "", "", false},
		{"idea= ", "", "", false},
		{"idea=a\nb", "", "", false},
		{"idea=x\n", "", "", false},
		{"idea=" + strings.Repeat("語", 200), "idea", strings.Repeat("語", 200), true},
		{"idea=" + strings.Repeat("x", 201), "", "", false},
	} {
		key, value, err := ParseTag(tc.input)
		if (err == nil) != tc.valid || key != tc.key || value != tc.value {
			t.Errorf("ParseTag(%q) = %q, %q, %v", tc.input, key, value, err)
		}
	}
}

func TestTagsPropagateWithoutChangingFingerprint(t *testing.T) {
	command := QueuedCommand{ID: "array", Command: []string{"echo", "ok"}, Array: &ArraySpec{First: 1, Last: 2}}
	before, err := Fingerprint(command, nil)
	if err != nil {
		t.Fatal(err)
	}
	command.Tags = map[string]string{"idea": "I-14"}
	after, err := Fingerprint(command, nil)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatal("tags changed the fingerprint")
	}
	for _, job := range QueueToJobs([]QueuedCommand{command}) {
		if job.Tags["idea"] != "I-14" {
			t.Errorf("job %s lost tags: %v", job.ID, job.Tags)
		}
	}
}
