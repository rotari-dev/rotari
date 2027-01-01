package interfaces

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// Deferred commands remain visible, and a schema change requires an explicit
// coverage review. The fingerprint is of sorted flag names, not implementation.
var pairInventory = map[string]struct {
	count       int
	fingerprint string
}{
	"init":          {0, "e3b0c44298fc1c14"},
	"config":        {8, "eda7e2429192d1cf"},
	"check":         {6, "bc250836712a03be"},
	"info":          {5, "0c5bb2ced81140c9"},
	"reset":         {6, "0f2241eed8e6f8d4"},
	"cancel":        {23, "af08f05e63d582c4"},
	"suspend":       {22, "8e05e6c208ce998b"},
	"resume":        {22, "8e05e6c208ce998b"},
	"resubmit":      {25, "ce73269a1f594773"},
	"delete":        {8, "a85d5ef2735f5ffd"},
	"basedirs":      {1, "9c7ab83027410026"},
	"projects":      {2, "264d74c73d80792f"},
	"gc":            {3, "4f8007fd85e880d5"},
	"unlock":        {7, "d81c735b2003da67"},
	"notes":         {11, "1d11f2feb495a27e"},
	"stickies":      {8, "73146d7f9c0a5863"},
	"change":        {71, "9964cbcbabbd138a"},
	"export":        {7, "36180bb4d09c2f4f"},
	"import":        {7, "32eb87a68c1692c7"},
	"remove":        {18, "a25913721d730dcf"},
	"show":          {47, "b731e06fb754243a"},
	"lineage":       {6, "5493b1b08a829857"},
	"status":        {5, "71b101e4f090120b"},
	"jobs":          {25, "7754cf475dfcb3fb"},
	"runs":          {18, "3640b9f30d85b81d"},
	"notifications": {7, "4d1579944fb2c3dd"},
	"usage":         {11, "950357eb1c7b06aa"},
	"wait":          {11, "11f567588a987695"},
	"add":           {43, "b27f0d928a596219"},
	"copy":          {38, "e031d6e4d237c975"},
	"run":           {88, "d5e26fa7039826fb"},
	"retry":         {88, "d5e26fa7039826fb"},
	"continue":      {10, "9fcc032abd76fb3d"},
	"server":        {3, "1bc5f18bd9dd276d"},
	"web":           {25, "b2c0c18d10d00106"},
	"tableview":     {4, "b9b47c755d34b032"},
	"mcp":           {10, "d3be1e56a9f7cba8"},
	"completion":    {0, "e3b0c44298fc1c14"},
	"schema":        {1, "02bd175f32972037"},
	"guide":         {0, "e3b0c44298fc1c14"},
	"version":       {0, "e3b0c44298fc1c14"},
	"env":           {0, "e3b0c44298fc1c14"},
	"bug-report":    {9, "e512e70acb7a9604"},
	"probe":         {12, "eb710081314ed37b"},
	"host-report":   {7, "b32d42c8f402b76b"},
	"probe-hosts":   {19, "f759089b6fd600ac"},
}

func TestCLIFlagPairInventory(t *testing.T) {
	e := support.NewEnv(t)
	commands := readPairSchema(t, e)
	seen := map[string]bool{}
	total, executable := 0, 0
	for _, c := range commands {
		seen[c.Name] = true
		var names []string
		for _, f := range c.Flags {
			names = append(names, f.Name)
		}
		fingerprint := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(names, " "))))[:16]
		want, ok := pairInventory[c.Name]
		if !ok || want.count != len(names) || want.fingerprint != fingerprint {
			t.Errorf("%s: schema changed; review samples/coverage: count=%d fingerprint=%s", c.Name, len(names), fingerprint)
		}
		pairs := len(commandFlagPairs(c))
		total += pairs
		coverage := "deferred: needs isolated command/subcommand adapter; see flag-pair coverage document"
		if pairAdapter(c.Name) != "" {
			executable += pairs
			coverage = "robustness/order; semantic witnesses separately"
		}
		t.Logf("%s: flags=%d pairs=%d %s", c.Name, len(names), pairs, coverage)
	}
	for name := range pairInventory {
		if !seen[name] {
			t.Errorf("stale inventory command %s", name)
		}
	}
	validatePairEquivalences(t, commands)
	t.Logf("pairs: generated=%d executable=%d deferred=%d", total, executable, total-executable)
}

func TestCLIFlagPairs(t *testing.T) {
	start := time.Now()
	f := newPairFixture(t)
	// Supply a real queue as well as history, so queue-scoped samples resolve
	// existing stages/matrices rather than failing on missing fixture data.
	f.e.MustRotari("copy", "--run-id", f.run, "--quiet")
	invocations := 0
	accepted, rejected := 0, 0
	for _, c := range readPairSchema(t, f.e) {
		if pairAdapter(c.Name) != "read" {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			for _, pair := range commandFlagPairs(c) {
				t.Run(pair.A.Name+"+"+pair.B.Name, func(t *testing.T) {
					aArgs, bArgs := f.sample(t, pair.A), f.sample(t, pair.B)
					base := pairReadBase(c.Name, f, pair.A, pair.B)
					ab := pairInvoke(t, f.e, append(append(base, aArgs...), bArgs...)...)
					ba := pairInvoke(t, f.e, append(append(base, bArgs...), aArgs...)...)
					invocations += 2
					assertPairOutcome(t, ab)
					assertPairOutcome(t, ba)
					if ab.Code == 0 {
						accepted++
					} else {
						rejected++
					}
					jsonOutput := pair.A.Name == "json" || pair.B.Name == "json"
					abOutput, err := pairComparableOutput(c.Name, jsonOutput, ab)
					if err != nil {
						t.Fatal(err)
					}
					baOutput, err := pairComparableOutput(c.Name, jsonOutput, ba)
					if err != nil {
						t.Fatal(err)
					}
					if ab.Code != ba.Code || abOutput != baOutput || ab.Stderr != ba.Stderr {
						t.Fatalf("order-dependent result:\n%s\n%s", ab, ba)
					}
				})
			}
		})
	}
	t.Logf("pairs accepted=%d explicitly rejected=%d invocations=%d elapsed=%s (includes fixture/schema)", accepted, rejected, invocations, time.Since(start))
}

func pairComparableOutput(command string, jsonOutput bool, result support.Result) (string, error) {
	if command != "usage" || !jsonOutput || result.Code != 0 {
		return result.Stdout, nil
	}
	var report map[string]json.RawMessage
	if err := json.Unmarshal([]byte(result.Stdout), &report); err != nil {
		return "", fmt.Errorf("decode Usage JSON: %w", err)
	}
	var computedAt string
	if err := json.Unmarshal(report["computed_at"], &computedAt); err != nil {
		return "", fmt.Errorf("decode Usage computed_at: %w", err)
	}
	if _, err := time.Parse(time.RFC3339, computedAt); err != nil {
		return "", fmt.Errorf("invalid Usage computed_at: %w", err)
	}
	delete(report, "computed_at")
	data, err := json.Marshal(report)
	return string(data), err
}

func TestUsageFlagPairComputedAt(t *testing.T) {
	first := support.Result{Stdout: `{"computed_at":"2026-12-14T08:02:17Z","total":{"attempts":3,"wall_seconds":42}}`}
	second := support.Result{Stdout: `{"computed_at":"2026-12-14T08:02:18Z","total":{"attempts":3,"wall_seconds":42}}`}
	a, err := pairComparableOutput("usage", true, first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := pairComparableOutput("usage", true, second)
	if err != nil || a != b {
		t.Fatalf("a computation-time boundary changed equivalent usage data:\n%s\n%s\n%v", a, b, err)
	}
	second.Stdout = strings.Replace(second.Stdout, `"attempts":3`, `"attempts":4`, 1)
	b, err = pairComparableOutput("usage", true, second)
	if err != nil || a == b {
		t.Fatalf("changed usage data was hidden: %s (%v)", b, err)
	}
	for _, invalid := range []string{`{"total":{}}`, `{"computed_at":null}`, `{"computed_at":42}`, `{"computed_at":"not-a-time"}`, `{"computed_at":`} {
		if _, err := pairComparableOutput("usage", true, support.Result{Stdout: invalid}); err == nil {
			t.Errorf("invalid Usage JSON was accepted: %s", invalid)
		}
	}
	for _, command := range []string{"show", "runs"} {
		got, err := pairComparableOutput(command, true, first)
		if err != nil || got != first.Stdout {
			t.Errorf("%s output changed: %s (%v)", command, got, err)
		}
	}
	for _, result := range []support.Result{{Code: 1, Stdout: "error output"}, {Stdout: "text report"}} {
		got, err := pairComparableOutput("usage", result.Code != 0, result)
		if err != nil || got != result.Stdout {
			t.Errorf("non-JSON or failed output changed: %s (%v)", got, err)
		}
	}
}

func pairReadBase(command string, f pairFixture, flags ...pairFlag) []string {
	if command == "jobs" || command == "runs" {
		if pairHasFlag(flags, "basedir") {
			return []string{command}
		}
		return []string{command, "--basedir", f.e.Base}
	}
	if command == "usage" {
		return []string{command, "--by", "script"}
	}
	if command == "lineage" && !pairHasFlag(flags, "run-id") {
		return []string{command, f.run}
	}
	return []string{command}
}

func pairShownIDs(t *testing.T, f pairFixture, r support.Result, mode string) []string {
	t.Helper()
	var ids []string
	if mode == "json" {
		ids = pairJSONIDs(t, r)
	} else {
		ids = pairTextIDs(f, r.Stdout, mode)
	}
	sort.Strings(ids)
	return ids
}

func pairJSONIDs(t *testing.T, r support.Result) []string {
	t.Helper()
	type jobID struct {
		ID string `json:"id"`
	}
	var shown struct {
		Summary *struct {
			Results []jobID `json:"results"`
		} `json:"summary"`
		Jobs []struct {
			Job jobID `json:"job"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &shown); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, r)
	}
	if shown.Summary == nil && shown.Jobs == nil {
		t.Fatalf("JSON has no summary or jobs projection: %s", r)
	}
	ids := []string{}
	if len(shown.Jobs) > 0 {
		for _, job := range shown.Jobs {
			ids = append(ids, job.Job.ID)
		}
	} else if shown.Summary != nil {
		for _, result := range shown.Summary.Results {
			ids = append(ids, result.ID)
		}
	}
	return ids
}

func pairTextIDs(f pairFixture, text, mode string) []string {
	known := map[string]bool{}
	for _, id := range f.jobs {
		known[id] = true
	}
	ids := []string{}
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(pairIDLine(line, mode))
		if len(fields) > 0 && (mode != "table" || known[fields[0]]) {
			ids = append(ids, fields[0])
		}
	}
	return ids
}

func pairIDLine(line, mode string) string {
	switch mode {
	case "logs", "failed-logs":
		if rest, ok := strings.CutPrefix(line, "=== Job: "); ok {
			return rest
		}
		return ""
	case "report":
		if rest, ok := strings.CutPrefix(line, "- Job ID: `"); ok {
			return strings.TrimSuffix(rest, "`")
		}
		return ""
	default:
		return line
	}
}

type pairEquivalence struct{ mode, selector, reason string }

// Narrow to this fixture's failed value; these entries do NOT skip selection
// equality, rejection, or robustness checks, only baseline-effect detection.
var pairEquivalences = []pairEquivalence{
	{"failed-logs", "failed", "--failed-logs already selects failed jobs (docs/INSPECT.md); --failed is redundant"},
	{"failed-logs", "filter-failed", "sample is failed: selecting failed jobs is redundant with --failed-logs"},
}

func TestCLIFlagPairObservability(t *testing.T) {
	covers(t, "SEL-11")
	f := newPairFixture(t)
	// Output modes x selectors: the table is an independent semantic witness. Most
	// combinations reject explicitly today; do not allow equal/empty output to
	// count as evidence that a selector works.
	for _, c := range readPairSchema(t, f.e) {
		if c.Name != "show" {
			continue
		}
		selectors := slices.DeleteFunc(slices.Clone(c.Flags), func(f pairFlag) bool { return !pairObservableSelector(f.Name) })
		for _, selector := range selectors {
			for _, mode := range []string{"json", "logs", "failed-logs", "report"} {
				t.Run("show/"+mode+"+"+selector.Name, func(t *testing.T) {
					assertPairObservable(t, f, selector, mode)
				})
			}
		}
	}
	t.Run("jobs/format+since", func(t *testing.T) {
		all := pairInvoke(t, f.e, "jobs", "--basedir", f.e.Base, "--format", "%a %n", "--since", "7d")
		running := pairInvoke(t, f.e, "jobs", "--basedir", f.e.Base, "--format", "%a %n", "--since", "0")
		if all.Code != 0 || running.Code != 0 || !strings.Contains(all.Stdout, "att_") || strings.Contains(running.Stdout, "att_") {
			t.Fatalf("--since has no effect across formatted output:\n%s\n%s", all, running)
		}
		if !strings.HasPrefix(all.Stdout, "ATTEMPT_ID") {
			t.Fatalf("--format ignored: %s", all)
		}
	})
}

func pairObservableSelector(name string) bool {
	switch name {
	case "failed", "success", "unfinished", "stage", "matrix":
		return true
	}
	return strings.HasPrefix(name, "filter-")
}

func pairEquivalenceReason(mode, selector string) string {
	for _, entry := range pairEquivalences {
		if entry.mode == mode && entry.selector == selector {
			return entry.reason
		}
	}
	return ""
}

func assertPairObservable(t *testing.T, f pairFixture, selector pairFlag, mode string) {
	t.Helper()
	reason := pairEquivalenceReason(mode, selector.Name)
	base := []string{"show", "--run-id", f.run}
	args := f.sample(t, selector)
	plain := pairInvoke(t, f.e, append(append([]string{}, base...), args...)...)
	assertPairOutcome(t, plain)
	combined := pairInvoke(t, f.e, append(append(append([]string{}, base...), "--"+mode), args...)...)
	assertPairOutcome(t, combined)
	if combined.Code != 0 {
		if reason != "" {
			t.Fatalf("stale equivalence: pair now rejects: %s", combined)
		}
		t.Logf("explicit rejection: %s", strings.TrimSpace(combined.Stderr))
		return // diagnosed rejection is not silent ignore
	}
	if plain.Code != 0 {
		t.Fatalf("pair accepted a selector without a valid table witness: %s", plain)
	}
	all := pairShownIDs(t, f, pairInvoke(t, f.e, base...), "table")
	selected := pairShownIDs(t, f, plain, "table")
	if len(all) == 0 {
		t.Fatal("fixture has no table jobs to select")
	}
	if reflect.DeepEqual(all, selected) {
		t.Fatalf("observation gap: --%s has no distinguishing table witness", selector.Name)
	}
	got := pairShownIDs(t, f, combined, mode)
	if !reflect.DeepEqual(got, selected) {
		t.Fatalf("silent-ignore/selection mismatch: table=%q %s=%q\n%s\n%s", selected, mode, got, plain, combined)
	}
	unfiltered := pairInvoke(t, f.e, append(append([]string{}, base...), "--"+mode)...)
	assertPairOutcome(t, unfiltered)
	assertPairBaselineEffect(t, mode, selector.Name, reason, reflect.DeepEqual(got, pairShownIDs(t, f, unfiltered, mode)))
}

func validatePairEquivalences(t *testing.T, commands []pairCommand) {
	t.Helper()
	flags := map[string]bool{}
	for _, c := range commands {
		if c.Name == "show" {
			for _, f := range c.Flags {
				flags[f.Name] = true
			}
		}
	}
	seen := map[string]bool{}
	for _, entry := range pairEquivalences {
		key := entry.mode + "+" + entry.selector
		if seen[key] || entry.reason == "" || !flags[entry.mode] || !flags[entry.selector] || !pairObservableSelector(entry.selector) {
			t.Errorf("invalid/stale equivalence entry: %+v", entry)
		}
		seen[key] = true
	}
}

func TestCLIFlagPairSamples(t *testing.T) {
	f := newPairFixture(t)
	f.e.MustRotari("copy", "--run-id", f.run, "--quiet")
	for _, c := range readPairSchema(t, f.e) {
		if pairAdapter(c.Name) != "read" {
			continue
		}
		for _, flag := range c.Flags {
			t.Run(c.Name+"/"+flag.Name, func(t *testing.T) {
				assertPairOutcome(t, pairInvoke(t, f.e, append(pairReadBase(c.Name, f, flag), f.sample(t, flag)...)...))
				if flag.ValueName == "" {
					assertPairOutcome(t, pairInvoke(t, f.e, append(pairReadBase(c.Name, f, flag), "--"+flag.Name+"=false")...))
				}
			})
		}
	}
	for _, name := range []string{"filter-failed", "filter-exit-code"} {
		t.Run("show/repeated-"+name, func(t *testing.T) {
			if name == "filter-failed" {
				assertPairOutcome(t, pairInvoke(t, f.e, "show", "--filter-failed", "--filter-success"))
				return
			}
			assertPairOutcome(t, pairInvoke(t, f.e, "show", "--"+name, "7", "--"+name, "9"))
		})
	}
}

func assertPairBaselineEffect(t *testing.T, mode, selector, reason string, equal bool) {
	t.Helper()
	if equal {
		if reason == "" {
			t.Fatalf("observation gap: %s+%s equals mode baseline without a reason", mode, selector)
		}
		t.Log(reason)
	} else if reason != "" {
		t.Fatalf("stale equivalence: %s+%s no longer equals baseline", mode, selector)
	}
}
