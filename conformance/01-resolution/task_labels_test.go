package resolution

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestTaskLabelsAreShownSafely checks that a label a job writes to
// $ROTARI_LABEL_FILE is shown as one safe line of at most 200 bytes in
// `show`, `show --json`, `jobs`, and `/api/run`, that a carried job shows the
// label of the attempt that produced its result, and that `--filter-label`
// selects by it (RES-32).
func TestTaskLabelsAreShownSafely(t *testing.T) {
	covers(t, "RES-32")
	e := support.NewEnv(t)
	const project = "labels"
	marker := filepath.Join(e.Root, "failed-once")
	plain := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "plain", "--",
		"sh", "-c", `printf 'lr=0.1\033[31m red\033]0;title\007\nsecond line\n' > "$ROTARI_LABEL_FILE"`))
	long := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "long", "--",
		"sh", "-c", `head -c 300 /dev/zero | tr '\0' a > "$ROTARI_LABEL_FILE"`))
	none := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "none", "--", "true"))
	flaky := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "flaky", "--",
		"sh", "-c", `if test -e "$0"; then echo second > "$ROTARI_LABEL_FILE"; exit 0; fi; : > "$0"; echo first > "$ROTARI_LABEL_FILE"; exit 3`, marker))
	e.RotariRun("run", "-p", project, "--quiet")
	e.RotariRun("retry", "-p", project, "--quiet")

	const wantPlain = "lr=0.1 red"
	wantLong := strings.Repeat("a", 197) + "…"
	want := map[string]string{plain: wantPlain, long: wantLong, none: "", flaky: "second"}

	var shown struct {
		RunID string `json:"run_id"`
		Jobs  []struct {
			Job struct {
				ID string `json:"id"`
			} `json:"job"`
			Label    string `json:"label"`
			Attempts []struct {
				Label string `json:"label"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	if len(shown.Jobs) != len(want) {
		t.Fatalf("show --json lists %d jobs, want %d:\n%s", len(shown.Jobs), len(want), output)
	}
	for _, job := range shown.Jobs {
		if job.Label != want[job.Job.ID] {
			t.Errorf("show --json label of %s = %q, want %q", job.Job.ID, job.Label, want[job.Job.ID])
		}
		if job.Job.ID == flaky && (len(job.Attempts) != 1 || job.Attempts[0].Label != "second") {
			t.Errorf("show --json attempts of flaky in the retry run = %+v, want one labelled second", job.Attempts)
		}
	}

	detail := e.MustRotari("show", "-p", project, plain, "--no-logs").Stdout
	if !strings.Contains(detail, "\nLabel: "+wantPlain+"\n") || strings.Contains(detail, "\x1b") || strings.Contains(detail, "\a") {
		t.Errorf("show %s does not give the label as one safe line:\n%q", plain, detail)
	}
	table := e.MustRotari("show", "-p", project, "--no-pager").Stdout
	if !strings.Contains(table, "LABEL") || !strings.Contains(table, wantPlain) || strings.Contains(table, "\x1b") {
		t.Errorf("show table does not give the labels safely:\n%q", table)
	}

	selected := e.MustRotari("show", "-p", project, "--filter-label", "^lr=", "--no-pager").Stdout
	for id, label := range want {
		if strings.Contains(selected, id) != (id == plain) {
			t.Errorf("show --filter-label ^lr= lists %s (label %q) = %t, want only %s:\n%s", id, label, strings.Contains(selected, id), plain, selected)
		}
	}

	var listed []struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	}
	jobsJSON := e.MustRotari("jobs", "--basedir", e.Base, project, "--json", "--since", "1h").Stdout
	if err := json.Unmarshal([]byte(jobsJSON), &listed); err != nil {
		t.Fatalf("jobs --json: %v\n%s", err, jobsJSON)
	}
	for _, row := range listed {
		if expected, ok := want[row.ID]; ok && row.Label != expected {
			t.Errorf("jobs --json label of %s = %q, want %q", row.ID, row.Label, expected)
		}
	}

	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(shown.RunID))
	var run struct {
		Jobs []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"jobs"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &run) != nil {
		t.Fatalf("/api/run: status %d: %s", response.Status, response.Body)
	}
	for _, job := range run.Jobs {
		if job.Label != want[job.ID] {
			t.Errorf("/api/run label of %s = %q, want %q", job.ID, job.Label, want[job.ID])
		}
	}
}

func TestNonRegularTaskLabelIsUnreadable(t *testing.T) {
	covers(t, "RES-32")
	e := support.NewEnv(t)
	const project = "special-label"
	e.MustRotari("add", "-p", project, "--", "sh", "-c", `ln -s /dev/null "$ROTARI_LABEL_FILE"`)
	e.MustRotari("run", "-p", project, "--quiet")
	if table := e.MustRotari("show", "-p", project).Stdout; !strings.Contains(table, "(unreadable)") {
		t.Errorf("show did not mark the label as unreadable:\n%s", table)
	}
	var shown struct {
		Jobs []struct {
			LabelError string `json:"label_error"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil {
		t.Fatal(err)
	}
	if len(shown.Jobs) != 1 || !strings.Contains(shown.Jobs[0].LabelError, "/label") || !strings.Contains(shown.Jobs[0].LabelError, "not a regular file") {
		t.Errorf("expected label_error naming the non-regular file:\n%s", output)
	}
}
