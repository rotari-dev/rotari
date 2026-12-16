package support

import (
	"strings"
	"testing"
)

func TestWithoutCoverageNoiseDropsOnlyTheMetaDataRace(t *testing.T) {
	const dir = "/tmp/covdata/process-1"
	const hash = "78bd54d2b50c6569433e3592aa53b78c"
	race := "error: coverage meta-data emit failed: writing " + dir + "/covmeta." + hash +
		": rename from " + dir + "/tmp.covmeta." + hash + "1797427616407406597 failed: rename " +
		dir + "/tmp.covmeta." + hash + "1797427616407406597 " + dir + "/covmeta." + hash +
		": no such file or directory\n\n"
	for _, c := range []struct{ name, in, want string }{
		{"alone", race, ""},
		{"among rotari output", "warning: first\n" + race + "error: last\n", "warning: first\nerror: last\n"},
		{"another directory", strings.ReplaceAll(race, dir, "/tmp/covdata/process-2"), strings.ReplaceAll(race, dir, "/tmp/covdata/process-2")},
		{"another cause", strings.ReplaceAll(race, "no such file or directory", "permission denied"), strings.ReplaceAll(race, "no such file or directory", "permission denied")},
		{"not at line start", "x" + race, "x" + race},
		{"no coverage text", "error: something\n", "error: something\n"},
	} {
		if got := withoutCoverageNoise(c.in, dir); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
