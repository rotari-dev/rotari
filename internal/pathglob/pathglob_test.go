package pathglob

import (
	"reflect"
	"testing"
)

func TestExpandAndMatch(t *testing.T) {
	expanded, err := Expand("out/{a,b}/**/*.csv")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(expanded, []string{"out/a/**/*.csv", "out/b/**/*.csv"}) {
		t.Fatalf("Expand = %q", expanded)
	}
	for _, test := range []struct {
		name string
		want bool
	}{
		{"out/a/x.csv", true},
		{"out/a/deep/er/x.csv", true},
		{"out/c/x.csv", false},
		{"out/a/x.txt", false},
	} {
		if got := Match(expanded[0], test.name) || Match(expanded[1], test.name); got != test.want {
			t.Errorf("Match(%q) = %v, want %v", test.name, got, test.want)
		}
	}
	for _, bad := range []string{"out//x", "out/[", ""} {
		if _, err := Expand(bad); err == nil {
			t.Errorf("Expand(%q) accepted an invalid pattern", bad)
		}
	}
}
