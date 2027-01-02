package web

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestSearchHistoryCombinesAncestorAndJobConditions(t *testing.T) {
	records := []HistorySearchRecord{
		{BaseDirID: "base-a", BaseDirPath: "/a", ProjectName: "alpha", RunID: "run-1", RunName: "nightly", RunStatus: "failed", JobID: "job-1", JobName: "build", JobStatus: "failed", Command: "make build", Timestamp: "2026-10-01T10:00:00Z"},
		{BaseDirID: "base-a", BaseDirPath: "/a", ProjectName: "alpha", RunID: "run-1", RunName: "nightly", RunStatus: "failed", JobID: "job-2", JobName: "test", JobStatus: "success", Command: "go test ./...", Timestamp: "2026-10-01T11:00:00Z"},
		{BaseDirID: "base-b", BaseDirPath: "/b", ProjectName: "beta", RunID: "run-2", RunName: "nightly", RunStatus: "success", JobID: "job-3", JobName: "build", JobStatus: "success", Command: "make build", Timestamp: "2026-10-02T10:00:00Z"},
	}
	request := HistorySearchRequest{Filters: []HistorySearchFilter{
		{Target: HistorySearchProject, Field: "project_name", Word: "ALPHA"},
		{Target: HistorySearchRun, Field: "run_name", Word: "nightly", Join: "and"},
		{Target: HistorySearchJob, Field: "command", Word: "go test", Join: "and"},
	}}
	got, err := SearchHistory(records, request)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 1 || got.Rows[0].Target != HistorySearchJob || got.Rows[0].BaseDirID != "base-a" || got.Rows[0].JobID != "job-2" {
		t.Fatalf("SearchHistory() = %#v, want alpha/run-1/job-2", got)
	}
}

func TestSearchHistoryUsesSingleResultTargetWithAncestorAttributes(t *testing.T) {
	records := []HistorySearchRecord{
		{BaseDirID: "base", ProjectName: "alpha", RunID: "run-a", RunName: "nightly", RunStatus: "failed", JobID: "job-a", JobName: "build", JobStatus: "failed", Command: "make build", Timestamp: "2026-10-01T10:00:00Z"},
		{BaseDirID: "base", ProjectName: "beta", RunID: "run-b", RunName: "nightly", RunStatus: "success", JobID: "job-b", JobName: "build", JobStatus: "success", Command: "make build", Timestamp: "2026-10-01T11:00:00Z"},
	}
	request := HistorySearchRequest{
		Target: HistorySearchJob,
		Filters: []HistorySearchFilter{
			{Target: HistorySearchProject, Field: "project_name", Word: "alpha"},
			{Target: HistorySearchRun, Field: "run_name", Word: "nightly", Join: "and"},
			{Target: HistorySearchJob, Field: "status", Word: "failed", Join: "and"},
		},
	}
	got, err := SearchHistory(records, request)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 1 || got.Rows[0].Target != HistorySearchJob || got.Rows[0].JobID != "job-a" {
		t.Fatalf("SearchHistory() = %#v, want the failed job under alpha/nightly", got)
	}
}

func TestSearchHistoryUsesPerConditionOrAndTimeWindow(t *testing.T) {
	records := []HistorySearchRecord{
		{BaseDirID: "base", ProjectName: "alpha", RunID: "run-1", RunStatus: "failed", JobID: "job-1", JobStatus: "failed", Command: "make build", Timestamp: "2026-10-01T10:00:00Z"},
		{BaseDirID: "base", ProjectName: "alpha", RunID: "run-1", RunStatus: "failed", JobID: "job-2", JobStatus: "success", Command: "go test ./...", Timestamp: "2026-10-02T10:00:00Z"},
	}
	request := HistorySearchRequest{
		Filters: []HistorySearchFilter{
			{Target: HistorySearchJob, Field: "command", Word: "make"},
			{Target: HistorySearchJob, Field: "status", Word: "success", Join: "or"},
		},
		From: "2026-10-02T00:00:00Z", To: "2026-10-02T23:59:59Z",
	}
	got, err := SearchHistory(records, request)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 1 || got.Rows[0].JobID != "job-2" {
		t.Fatalf("SearchHistory() = %#v, want only in-range successful job", got)
	}
}

func TestSearchHistoryIgnoreCaseAndFuzzyOptions(t *testing.T) {
	records := []HistorySearchRecord{{
		BaseDirID: "base", ProjectName: "alpha", RunID: "run-1",
		JobID: "job-1", Command: "make build", JobStatus: "failed",
		Timestamp: "2026-10-01T10:00:00Z",
	}}
	request := HistorySearchRequest{
		Target: HistorySearchJob,
		Filters: []HistorySearchFilter{{
			Target: HistorySearchJob, Field: "command", Word: "BUILD",
		}},
	}
	got, err := SearchHistory(records, request)
	if err != nil || got.Total != 1 {
		t.Fatalf("default ignore-case search = (%#v, %v), want one match", got, err)
	}
	request.CaseSensitive = true
	got, err = SearchHistory(records, request)
	if err != nil || got.Total != 0 {
		t.Fatalf("case-sensitive search = (%#v, %v), want no match", got, err)
	}
	request.CaseSensitive = false
	request.Filters[0].Word = "biuld"
	got, err = SearchHistory(records, request)
	if err != nil || got.Total != 0 {
		t.Fatalf("exact search with a typo = (%#v, %v), want no match", got, err)
	}
	request.Fuzzy = true
	got, err = SearchHistory(records, request)
	if err != nil || got.Total != 1 {
		t.Fatalf("fuzzy search with a typo = (%#v, %v), want one match", got, err)
	}
	request.Filters[0].Field = "status"
	request.Filters[0].Word = "fail"
	got, err = SearchHistory(records, request)
	if err != nil || got.Total != 0 {
		t.Fatalf("fuzzy status search = (%#v, %v), want exact enum match only", got, err)
	}
}

func TestSearchHistoryMatchesSavedDiagnosisNameExactly(t *testing.T) {
	records := []HistorySearchRecord{
		{BaseDirID: "base", ProjectName: "alpha", RunID: "run-1", JobID: "job-1", JobName: "train", Diagnosis: "Out of memory\nCUDA error"},
	}
	request := HistorySearchRequest{
		Target:  HistorySearchJob,
		Filters: []HistorySearchFilter{{Target: HistorySearchJob, Field: "diagnosis", Word: "Out of memory"}},
	}
	got, err := SearchHistory(records, request)
	if err != nil || got.Total != 1 || got.Rows[0].JobID != "job-1" {
		t.Fatalf("diagnosis search = (%#v, %v), want matching job", got, err)
	}
	request.Filters[0].Word = "Out of"
	got, err = SearchHistory(records, request)
	if err != nil || got.Total != 0 {
		t.Fatalf("partial diagnosis search = (%#v, %v), want exact dropdown match", got, err)
	}
}

func TestSearchHistoryMatchesJobHostAndWorkingDirectory(t *testing.T) {
	records := []HistorySearchRecord{{
		BaseDirID: "base", ProjectName: "alpha", RunID: "run-1",
		JobID: "job-1", JobName: "train", Host: "gpu-node-07 gpu-node-08",
		WorkingDirectory: "/scratch/project/train", Timestamp: "2026-10-01T10:00:00Z",
	}}
	for _, test := range []struct {
		field string
		word  string
	}{
		{field: "host", word: "GPU-NODE-08"},
		{field: "working_directory", word: "/scratch/project"},
	} {
		request := HistorySearchRequest{
			Target:  HistorySearchJob,
			Filters: []HistorySearchFilter{{Target: HistorySearchJob, Field: test.field, Word: test.word}},
		}
		got, err := SearchHistory(records, request)
		if err != nil || got.Total != 1 || got.Rows[0].JobID != "job-1" {
			t.Errorf("search %s=%q = (%#v, %v), want job-1", test.field, test.word, got, err)
		}
	}
}

func TestSearchHistoryMatchesRunHostAndWorkingDirectory(t *testing.T) {
	records := []HistorySearchRecord{{
		BaseDirID: "base", ProjectName: "alpha", RunID: "run-1",
		RunHost: "login-node-02", RunWorkingDirectory: "/work/project",
		Timestamp: "2026-10-01T10:00:00Z",
	}}
	for _, test := range []struct {
		field string
		word  string
	}{
		{field: "host", word: "login-node-02"},
		{field: "working_directory", word: "/work/project"},
	} {
		request := HistorySearchRequest{
			Target:  HistorySearchRun,
			Filters: []HistorySearchFilter{{Target: HistorySearchRun, Field: test.field, Word: test.word}},
		}
		got, err := SearchHistory(records, request)
		if err != nil || got.Total != 1 || got.Rows[0].RunID != "run-1" {
			t.Errorf("search run %s=%q = (%#v, %v), want run-1", test.field, test.word, got, err)
		}
	}
}

func TestSearchHistoryDeduplicatesRunsAndPaginatesDeterministically(t *testing.T) {
	records := []HistorySearchRecord{
		{BaseDirID: "base", ProjectName: "alpha", RunID: "run-1", RunName: "nightly", RunStatus: "success", RunFinished: "2026-10-02T10:00:00Z", Timestamp: "2026-10-02T10:00:00Z"},
		{BaseDirID: "base", ProjectName: "alpha", RunID: "run-1", RunName: "nightly", RunStatus: "success", RunFinished: "2026-10-02T10:00:00Z", JobID: "job-1", JobName: "build", Timestamp: "2026-10-02T10:00:00Z"},
		{BaseDirID: "base", ProjectName: "alpha", RunID: "run-0", RunName: "nightly", RunStatus: "success", RunFinished: "2026-10-01T10:00:00Z", Timestamp: "2026-10-01T10:00:00Z"},
	}
	request := HistorySearchRequest{Filters: []HistorySearchFilter{{Target: HistorySearchRun, Field: "run_name", Word: "nightly"}}, Limit: 1, Offset: 1}
	got, err := SearchHistory(records, request)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 2 || got.Limit != 1 || len(got.Rows) != 1 || got.Rows[0].RunID != "run-0" {
		t.Fatalf("SearchHistory() = %#v, want second unique run", got)
	}
}

func TestValidateHistorySearchRequestRejectsUnsupportedFields(t *testing.T) {
	request := HistorySearchRequest{Filters: []HistorySearchFilter{{Target: HistorySearchJob, Field: "project_name", Word: "alpha"}}}
	if err := ValidateHistorySearchRequest(request); err == nil {
		t.Fatal("ValidateHistorySearchRequest() accepted an unsupported job field")
	}
}

func TestValidateHistorySearchRequestRejectsConditionMoreSpecificThanTarget(t *testing.T) {
	request := HistorySearchRequest{
		Target:  HistorySearchRun,
		Filters: []HistorySearchFilter{{Target: HistorySearchJob, Field: "command", Word: "make"}},
	}
	if err := ValidateHistorySearchRequest(request); err == nil {
		t.Fatal("ValidateHistorySearchRequest() accepted a job condition for run results")
	}
}

// TestSearchHistoryForJobsLeavesOutRunRecords: each run also contributes a
// record without a job, which a project or run condition matches; a search
// for jobs returns only the run's jobs, never a row for that record.
func TestSearchHistoryForJobsLeavesOutRunRecords(t *testing.T) {
	records := []HistorySearchRecord{
		{BaseDirID: "base", ProjectName: "alpha", RunID: "run-a", RunName: "nightly", RunStatus: "success", Timestamp: "2026-10-01T09:00:00Z"},
		{BaseDirID: "base", ProjectName: "alpha", RunID: "run-a", RunName: "nightly", RunStatus: "success", JobID: "job-a", JobName: "build", JobStatus: "success", Command: "make", Timestamp: "2026-10-01T10:00:00Z"},
	}
	for _, target := range []string{HistorySearchProject, HistorySearchRun} {
		field := map[string]string{HistorySearchProject: "project_name", HistorySearchRun: "run_name"}[target]
		word := map[string]string{HistorySearchProject: "alpha", HistorySearchRun: "nightly"}[target]
		got, err := SearchHistory(records, HistorySearchRequest{Target: HistorySearchJob, Filters: []HistorySearchFilter{{Target: target, Field: field, Word: word}}})
		if err != nil {
			t.Fatal(err)
		}
		if got.Total != 1 || len(got.Rows) != 1 || got.Rows[0].JobID != "job-a" {
			t.Errorf("jobs where %s = %q: %#v, want only job-a", field, word, got)
		}
	}
	got, err := SearchHistory(records, HistorySearchRequest{Target: HistorySearchRun, Filters: []HistorySearchFilter{{Target: HistorySearchProject, Field: "project_name", Word: "alpha"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 1 || got.Rows[0].RunID != "run-a" {
		t.Errorf("runs of alpha = %#v, want run-a", got)
	}
}

// Each attribute matches as its kind needs: a KEY=VALUE tag exactly, a commit
// from its start, a failure kind as a whole, and a text by any part.
func TestSearchHistoryMatchesRecordedFacts(t *testing.T) {
	records := []HistorySearchRecord{{
		BaseDirID: "base", ProjectName: "alpha", RunID: "run", JobID: "job", Timestamp: "2026-10-01T10:00:00Z",
		RunStartedBy: "mcp · agent-seven", RunCommits: []string{"89281f8c3a1b", "rkrxnpyk"},
		RunNotes: []string{"Baseline run"}, JobNotes: []string{"diverged", "restarted"},
		Tags: map[string]string{"lr": "0.10", "idea": "I-14"}, Label: "fold three",
		FailureKinds: []string{"oom", "signal"}, Matrix: "sweep",
	}}
	for _, test := range []struct {
		target, field, word  string
		caseSensitive, fuzzy bool
		want                 int
	}{
		{target: "job", field: "tag", word: "LR=0.10", want: 1},
		{target: "job", field: "tag", word: "LR=0.10", caseSensitive: true},
		{target: "job", field: "tag", word: "lr=0.1"},
		{target: "job", field: "tag", word: "r=0.10"},
		{target: "job", field: "tag", word: "0.1", want: 1},
		{target: "job", field: "tag", word: "ide", want: 1},
		{target: "job", field: "label", word: "three", want: 1},
		{target: "job", field: "label", word: "thre fold", fuzzy: true, want: 1},
		{target: "job", field: "failure_kind", word: "signal", want: 1},
		{target: "job", field: "failure_kind", word: "sign"},
		{target: "job", field: "matrix", word: "swe", want: 1},
		{target: "job", field: "note", word: "restart", want: 1},
		{target: "job", field: "note", word: "baseline"},
		{target: "run", field: "note", word: "baseline", want: 1},
		{target: "run", field: "note", word: "diverged"},
		{target: "run", field: "started_by", word: "agent-seven", want: 1},
		{target: "run", field: "commit", word: "89281F8", want: 1},
		{target: "run", field: "commit", word: "rkrx", want: 1},
		{target: "run", field: "commit", word: "9281f8"},
	} {
		got, err := SearchHistory(records, HistorySearchRequest{
			Target: HistorySearchJob, CaseSensitive: test.caseSensitive, Fuzzy: test.fuzzy,
			Filters: []HistorySearchFilter{{Target: test.target, Field: test.field, Word: test.word}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got.Total != test.want {
			t.Errorf("%+v: total = %d", test, got.Total)
		}
	}
}

// A run is named as unread only when what could not be read decides whether it
// matches.
func TestSearchHistoryReportsOnlyDecidingUnreadFields(t *testing.T) {
	note := HistorySearchField{HistorySearchRun, "note"}
	records := []HistorySearchRecord{
		{ProjectName: "alpha", RunID: "run", RunStarted: "2026-10-01T10:00:00Z", Unread: map[HistorySearchField]string{note: "broken notes"}},
		{ProjectName: "alpha", RunID: "run", RunStarted: "2026-10-01T10:00:00Z", JobID: "job", Unread: map[HistorySearchField]string{note: "broken notes"}},
	}
	project := func(word string) HistorySearchFilter {
		return HistorySearchFilter{Target: HistorySearchProject, Field: "project_name", Word: word}
	}
	noted := func(join string) HistorySearchFilter {
		return HistorySearchFilter{Target: HistorySearchRun, Field: "note", Word: "x", Join: join}
	}
	for _, test := range []struct {
		name          string
		filters       []HistorySearchFilter
		from          string
		total, unread int
	}{
		{name: "deciding", filters: []HistorySearchFilter{noted("")}, unread: 1},
		{name: "and with a match", filters: []HistorySearchFilter{project("alpha"), noted("and")}, unread: 1},
		{name: "and with a mismatch", filters: []HistorySearchFilter{project("beta"), noted("and")}},
		{name: "or with a match", filters: []HistorySearchFilter{project("alpha"), noted("or")}, total: 1},
		{name: "not asked", filters: []HistorySearchFilter{project("beta")}},
		{name: "outside the time range", filters: []HistorySearchFilter{noted("")}, from: "2026-10-02T00:00:00Z"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := SearchHistory(records, HistorySearchRequest{Target: HistorySearchRun, Filters: test.filters, From: test.from})
			if err != nil {
				t.Fatal(err)
			}
			if got.Total != test.total || len(got.Unread) != test.unread {
				t.Fatalf("SearchHistory() = %+v, want total %d and %d unread", got, test.total, test.unread)
			}
		})
	}
}

// The search page offers exactly the attributes and failure kinds the server
// knows.
func TestHistorySearchPageOffersEveryField(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	code, err := os.ReadFile("../webui/assets/web_app_search.js")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("node", "-")
	command.Stdin = strings.NewReader(string(code) + "\nconsole.log(JSON.stringify({ fields: historySearchFieldOptions, kinds: historySearchFailureKinds }));\n")
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		Fields map[string][]struct{ Target, Value string }
		Kinds  []string
	}
	if err := json.Unmarshal(output, &page); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(page.Kinds, model.FailureKindValues()) {
		t.Errorf("failure kinds = %v, want %v", page.Kinds, model.FailureKindValues())
	}
	for _, result := range []string{HistorySearchProject, HistorySearchRun, HistorySearchJob} {
		var offered, known []string
		for _, field := range page.Fields[result] {
			offered = append(offered, field.Target+":"+field.Value)
		}
		for target, fields := range historySearchFields {
			if historySearchTargetRank(target) > historySearchTargetRank(result) {
				continue
			}
			for field := range fields {
				known = append(known, target+":"+field)
			}
		}
		slices.Sort(offered)
		slices.Sort(known)
		if !slices.Equal(offered, known) {
			t.Errorf("%s results offer %v, want %v", result, offered, known)
		}
	}
}

// A job's log is read only while the other conditions and the time range leave
// open whether the job matches.
func TestSearchHistoryReadsLogsOnlyWhenTheyDecide(t *testing.T) {
	command := func(word, join string) HistorySearchFilter {
		return HistorySearchFilter{Target: HistorySearchJob, Field: "command", Word: word, Join: join}
	}
	log := func(word, join string) HistorySearchFilter {
		return HistorySearchFilter{Target: HistorySearchJob, Field: "log", Word: word, Join: join}
	}
	for _, test := range []struct {
		name                 string
		filters              []HistorySearchFilter
		from                 string
		total, unread, reads int
	}{
		{name: "found", filters: []HistorySearchFilter{log("nan", "")}, total: 1, reads: 1},
		{name: "not found", filters: []HistorySearchFilter{log("other", "")}, reads: 1},
		{name: "log before a mismatch", filters: []HistorySearchFilter{log("nan", ""), command("eval", "and")}},
		{name: "or with a match", filters: []HistorySearchFilter{command("train", ""), log("nan", "or")}, total: 1},
		{name: "second log not needed", filters: []HistorySearchFilter{log("nan", ""), log("other", "or")}, total: 1, reads: 1},
		{name: "unreadable", filters: []HistorySearchFilter{log("broken", "")}, unread: 1, reads: 1},
		{name: "unreadable beside a match", filters: []HistorySearchFilter{log("broken", ""), log("nan", "or")}, total: 1, reads: 2},
		{name: "outside the time range", filters: []HistorySearchFilter{log("nan", "")}, from: "2026-10-02T00:00:00Z"},
	} {
		t.Run(test.name, func(t *testing.T) {
			reads := 0
			record := HistorySearchRecord{RunID: "run", JobID: "job", Command: "train", Timestamp: "2026-10-01T10:00:00Z",
				SearchLog: func(word string, _ bool) (bool, error) {
					reads++
					if word == "broken" {
						return false, errors.New("cannot read")
					}
					return word == "nan", nil
				}}
			got, err := SearchHistory([]HistorySearchRecord{record}, HistorySearchRequest{Filters: test.filters, From: test.from})
			if err != nil {
				t.Fatal(err)
			}
			if got.Total != test.total || len(got.Unread) != test.unread || reads != test.reads {
				t.Fatalf("SearchHistory() = %+v after %d reads, want total %d, %d unread, %d reads", got, reads, test.total, test.unread, test.reads)
			}
		})
	}
}
