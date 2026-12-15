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

// TestQuotedTextMatchesOnlyItself checks that a quoted directory with glob
// characters joins a pattern literally: it expands, matches its own name,
// and does not match what its characters would as a glob.
func TestQuotedTextMatchesOnlyItself(t *testing.T) {
	dir := "tmp/w[x]/a*b/{c,d}"
	pattern := QuoteMeta(dir) + "/out/*.txt"
	expanded, err := Expand(pattern)
	if err != nil || len(expanded) != 1 {
		t.Fatalf("Expand(%q) = %v, %v", pattern, expanded, err)
	}
	if !Match(expanded[0], "tmp/w[x]/a*b/{c,d}/out/y.txt") {
		t.Fatalf("%q does not match its own directory", expanded[0])
	}
	if Match(expanded[0], "tmp/wx/aZb/{c,d}/out/y.txt") {
		t.Fatalf("%q matches the directory as a glob", expanded[0])
	}
	if prefix := LiteralPrefix(pattern); prefix != dir+"/out/" {
		t.Fatalf("LiteralPrefix = %q", prefix)
	}
	if HasMeta(QuoteMeta(dir)) || !HasMeta(pattern) || Unescape(QuoteMeta(dir)) != dir {
		t.Fatal("HasMeta/Unescape disagree with QuoteMeta")
	}
}
