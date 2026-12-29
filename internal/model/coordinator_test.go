package model

import (
	"strings"
	"testing"
)

func TestSchedulerJobEnvironmentRequiresAnAllocation(t *testing.T) {
	for _, test := range []struct {
		name string
		env  map[string]string
		want string
	}{
		{"empty Slurm ID", map[string]string{"SLURM_JOB_ID": " ", "PBS_JOBID": "17.server"}, "PBS job 17.server"},
		{"SGE root without job", map[string]string{"SGE_ROOT": "/grid"}, ""},
		{"generic job ID", map[string]string{"JOB_ID": "17"}, ""},
		{"Slurm end unavailable", map[string]string{"SLURM_JOB_ID": "17", "SLURM_JOB_END_TIME": "unknown"}, "end time unknown"},
		{"Slurm zero end", map[string]string{"SLURM_JOB_ID": "17", "SLURM_JOB_END_TIME": "0"}, "end time unknown"},
		{"Slurm end outside RFC3339", map[string]string{"SLURM_JOB_ID": "17", "SLURM_JOB_END_TIME": "9223372036854775807"}, "end time unknown"},
		{"HTCondor slot", map[string]string{"_CONDOR_JOB_AD": "/scratch/.job.ad", "_CONDOR_SLOT": "slot1_2"}, "HTCondor job in slot1_2"},
		{"HTCondor without a slot", map[string]string{"_CONDOR_JOB_AD": "/scratch/.job.ad"}, "HTCondor job in an unnamed slot"},
		{"Slurm before inherited PBS", map[string]string{"SLURM_JOB_ID": "17", "PBS_JOBID": "99.server"}, "Slurm job 17"},
	} {
		t.Run(test.name, func(t *testing.T) {
			job := DetectSchedulerJob(func(key string) string { return test.env[key] })
			if test.want == "" {
				if job != nil {
					t.Fatalf("unrelated environment detected as %+v", job)
				}
			} else if job == nil || !strings.Contains(job.Label(), test.want) {
				t.Fatalf("allocation = %+v, want %q", job, test.want)
			}
		})
	}
}
