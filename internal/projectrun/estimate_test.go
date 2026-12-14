package projectrun

import (
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/usage"
)

func TestEstimateRunDurationUsesLongestJobOrConcurrencyAverage(t *testing.T) {
	jobs := []model.JobSpec{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	estimates := map[string]*usage.DurationEstimate{
		"a": {MedianSeconds: 60},
		"b": {MedianSeconds: 60},
		"c": {MedianSeconds: 60},
	}
	if got := estimateRunDuration(jobs, estimates, 4); got == nil || got.Seconds != 60 || got.Method != "longest-job" || got.Concurrency != 4 {
		t.Errorf("estimate with concurrency 4 = %+v, want 60s longest-job", got)
	}
	if got := estimateRunDuration(jobs, estimates, 2); got == nil || got.Seconds != 90 || got.Method != "sum-divided-by-concurrency" || got.Concurrency != 2 {
		t.Errorf("estimate with concurrency 2 = %+v, want 90s sum-divided-by-concurrency", got)
	}
	estimates["a"].MedianSeconds = 120
	if got := estimateRunDuration(jobs, estimates, 2); got == nil || got.Seconds != 120 {
		t.Errorf("estimate with a longer job = %+v, want the 120s longest-job lower bound", got)
	}
	estimates["b"] = nil
	if got := estimateRunDuration(jobs, estimates, 2); got != nil {
		t.Errorf("estimate with a job without history = %+v, want unavailable", got)
	}
}
