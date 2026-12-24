package hostprobe

import (
	"reflect"
	"testing"
	"time"
)

// What a probe found not met is asked again until a later one meets as much
// of it, and only as far as the node can be at fault.
func TestStillUnmet(t *testing.T) {
	number := func(value int) *int { return &value }
	at := func(minute int, verdicts ...Verdict) Probed {
		return Probed{Report: Report{ProbedAt: time.Unix(int64(minute)*60, 0), Requirements: verdicts}}
	}
	gpus := func(want string, usable, allocated *int) Probed {
		probed := at(1, Verdict{Kind: RequireGPUs, Want: want})
		probed.Report.GPUs.Usable, probed.AllocatedGPUs = usable, allocated
		return probed
	}
	relative := at(1, Verdict{Kind: RequireWritable, Path: "out"})
	relative.Report.Disks = []Disk{{Path: "/work", Roles: []string{RoleWorkingDirectory}}}
	verdict := func(kind, path, want string, met bool) Verdict {
		return Verdict{Kind: kind, Path: path, Want: want, Met: met}
	}
	for _, test := range []struct {
		name    string
		reports []Probed
		want    []string
	}{
		{"met", []Probed{at(1, verdict(RequireWritable, "/a", "", true))}, nil},
		{"met later, given out of order", []Probed{at(2, verdict(RequireWritable, "/a", "", true)), at(1, verdict(RequireWritable, "/a/", "", false))}, nil},
		{"met before", []Probed{at(1, verdict(RequireWritable, "/a", "", true)), at(2, verdict(RequireWritable, "/a", "", false))}, []string{"writable /a"}},
		{"another checked later, newest first", []Probed{at(1, verdict(RequireWritable, "/a", "", false)), at(2, verdict(RequireWritable, "/b", "", false), verdict(RequireWritable, "/c", "", true))}, []string{"writable /b", "writable /a"}},
		{"less free met later", []Probed{at(1, verdict(RequireFree, "/a", "50 GiB", false)), at(2, verdict(RequireFree, "/a", "10 GiB", true))}, []string{"free /a=50G"}},
		{"more free met later", []Probed{at(1, verdict(RequireFree, "/a", "50 GiB", false)), at(2, verdict(RequireFree, "/a", "1.5 TiB", true))}, nil},
		{"the most asked", []Probed{at(1, verdict(RequireFree, "/a", "1.5 TiB", false)), at(2, verdict(RequireFree, "/a", "50 GiB", false))}, []string{"free /a=1536G"}},
		{"CUDA", []Probed{at(1, verdict(RequireCUDA, "", "12.10", false)), at(2, verdict(RequireCUDA, "", "12.9", true))}, []string{"cuda 12.10"}},
		{"unreadable without a probe", []Probed{Unreadable(time.Unix(60, 0), []string{"/a", "", "/b"}), at(2, verdict(RequireReadable, "/b", "", true))}, []string{"readable /a"}},
		{"read before", []Probed{at(1, verdict(RequireReadable, "/a", "", true)), Unreadable(time.Unix(120, 0), []string{"/a"})}, []string{"readable /a"}},
		{"CUDA does not start", []Probed{at(1, verdict(RequireCUDAInit, "", "", false))}, []string{"cuda_init "}},
		{"CUDA started later", []Probed{at(1, verdict(RequireCUDAInit, "", "", false)), at(2, verdict(RequireCUDAInit, "", "", true))}, nil},
		{"CUDA without an allocated GPU", []Probed{{AllocatedGPUs: number(0), Report: at(1, verdict(RequireCUDAInit, "", "", false)).Report}}, nil},
		{"a relative directory", []Probed{relative}, []string{"writable /work/out"}},
		{"a relative directory of an unknown place", []Probed{at(1, verdict(RequireWritable, "out", "", false))}, nil},
		{"shared by other nodes", []Probed{at(1, Verdict{Kind: RequireFree, Path: "/nfs", Want: "1 GiB", Scope: "shared"})}, nil},
		{"the job's allocation", []Probed{at(1, verdict(RequireCPUs, "", "8", false), verdict(RequireMemory, "", "8 GiB", false))}, nil},
		{"a GPU lost", []Probed{gpus("2", number(1), number(2))}, []string{"gpus 2"}},
		{"GPUs unknown", []Probed{gpus("2", nil, number(4))}, []string{"gpus 2"}},
		{"fewer allocated", []Probed{gpus("4", number(2), number(2))}, nil},
		{"fewer allocated, one lost", []Probed{gpus("4", number(1), number(2))}, []string{"gpus 2"}},
		{"allocation unknown, none seen", []Probed{gpus("8", number(0), nil)}, []string{"gpus 1"}},
		{"allocation unknown, some seen", []Probed{gpus("8", number(2), nil)}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			var got []string
			for _, check := range StillUnmet(test.reports) {
				if check.AskAgain {
					got = append(got, check.Kind+" "+check.Option())
				}
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("asked again = %q, want %q", got, test.want)
			}
		})
	}
}
