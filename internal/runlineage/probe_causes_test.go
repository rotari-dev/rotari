package runlineage

import (
	"reflect"
	"testing"

	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/model"
)

func failedFor(kind, cause string, requirements ...hostprobe.Verdict) ProbeNeed {
	need := ProbeNeed{Failure: JobFailure{Kind: kind, Cause: cause}}
	if len(requirements) > 0 {
		need.Probes = []hostprobe.Probed{{Report: hostprobe.Report{Requirements: requirements}}}
	}
	return need
}

// A probe names the causes it does not look at, and leaves out only a failure
// whose own probe missed requirements that are all asked again.
func TestProbeTargetNamesTheCausesItDoesNotCheck(t *testing.T) {
	unwritable := hostprobe.Verdict{Kind: hostprobe.RequireWritable, Path: "/data"}
	shared := hostprobe.Verdict{Kind: hostprobe.RequireFree, Path: "/data", Want: "50 GiB", Scope: "shared"}
	met := hostprobe.Verdict{Kind: hostprobe.RequireWritable, Path: "/data", Met: true}
	const unmet = model.FailureKindUnmetRequirement
	for _, test := range []struct {
		name  string
		needs []ProbeNeed
		want  []string
	}{
		{"no failure", []ProbeNeed{{}}, nil},
		{"most frequent first, then by name", []ProbeNeed{
			failedFor("diagnosis", "b"), failedFor("diagnosis", "c"), failedFor("diagnosis", "a"), failedFor("diagnosis", "c"), {},
		}, []string{"c", "a", "b"}},
		{"unmet requirement asked again", []ProbeNeed{failedFor(unmet, "requirement", unwritable)}, nil},
		{"unmet requirement found by its log", []ProbeNeed{failedFor("diagnosis", model.ProbeRequirementNotMetRule, unwritable)}, nil},
		{"unmet requirement beside another cause", []ProbeNeed{failedFor(unmet, "requirement", unwritable), failedFor("diagnosis", "Python exception")}, []string{"Python exception"}},
		{"another cause after a missed requirement", []ProbeNeed{failedFor("diagnosis", "Python exception", unwritable)}, []string{"Python exception"}},
		{"unmet requirement of every node", []ProbeNeed{failedFor(unmet, "requirement", unwritable, shared)}, []string{"requirement"}},
		{"unmet requirement without a report", []ProbeNeed{failedFor(unmet, "requirement")}, []string{"requirement"}},
		{"unmet requirement with a report that met all", []ProbeNeed{failedFor(unmet, "requirement", met)}, []string{"requirement"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := NewProbeTarget("gpu12", test.needs, nil).NotChecked; !reflect.DeepEqual(got, test.want) {
				t.Errorf("not checked = %q, want %q", got, test.want)
			}
		})
	}
}
