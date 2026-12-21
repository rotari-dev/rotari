package written

import (
	"strings"
	"testing"
	"time"
)

func TestDeclaredCollisionsFindsLiteralGlobAndIdenticalGlob(t *testing.T) {
	tests := []struct {
		name         string
		declarations []DeclaredOutput
		want         string
	}{
		{
			name: "same literal",
			declarations: []DeclaredOutput{
				{JobID: "a", Pattern: "out/result.csv"},
				{JobID: "b", Pattern: "out/./result.csv"},
			},
			want: "name the same output",
		},
		{
			name: "literal and glob",
			declarations: []DeclaredOutput{
				{JobID: "a", Pattern: "out/result.csv"},
				{JobID: "b", Pattern: "out/*.csv"},
			},
			want: "may name the same output",
		},
		{
			name: "identical globs",
			declarations: []DeclaredOutput{
				{JobID: "a", Pattern: "out/*.csv"},
				{JobID: "b", Pattern: "out/*.csv"},
			},
			want: "may write the same files",
		},
		{
			name: "different bases",
			declarations: []DeclaredOutput{
				{JobID: "a", Pattern: "out/result.csv", WorkingDirectory: "/one"},
				{JobID: "b", Pattern: "out/result.csv", WorkingDirectory: "/two"},
			},
		},
		{
			name: "unresolved variable",
			declarations: []DeclaredOutput{
				{JobID: "a", Pattern: "out/$TASK.csv"},
				{JobID: "b", Pattern: "out/$TASK.csv"},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			warnings, err := DeclaredCollisions(test.declarations, "", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if test.want == "" {
				if len(warnings) != 0 {
					t.Fatalf("warnings = %q, want none", warnings)
				}
			} else if len(warnings) != 1 || !strings.Contains(warnings[0], test.want) {
				t.Fatalf("warnings = %q, want one containing %q", warnings, test.want)
			}
		})
	}
}

func TestDeclaredCollisionsFindsOtherJobInWrittenIndex(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	_, _, err := Record(dir, Attempt{
		Project: "old-project", RunID: "run-old", JobID: "old-job", JobName: "old-name", AttemptID: "att-old",
		Fingerprint: "old-definition", StartedAt: now.Add(-time.Hour), FinishedAt: now.Add(-time.Minute), Paths: []string{"/work/results.csv"},
	}, now)
	if err != nil {
		t.Fatal(err)
	}

	declaration := DeclaredOutput{Project: "new-project", JobID: "new-job", Fingerprint: "new-definition", Pattern: "/work/results.csv"}
	warnings, err := DeclaredCollisions([]DeclaredOutput{declaration}, dir, now, "new-job")
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "old-project job old-name") {
		t.Fatalf("index collision = %q, %v", warnings, err)
	}
	declaration.Project, declaration.JobID = "old-project", "old-job"
	warnings, err = DeclaredCollisions([]DeclaredOutput{declaration}, dir, now, "old-job")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("same-job index collision = %q, %v; want none", warnings, err)
	}
	declaration.Project, declaration.JobID, declaration.Fingerprint = "new-project", "new-job", "old-definition"
	warnings, err = DeclaredCollisions([]DeclaredOutput{declaration}, dir, now, "new-job")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("same-fingerprint index collision = %q, %v; want none", warnings, err)
	}
}

func TestValidateDeclaredPatterns(t *testing.T) {
	tests := []struct {
		name     string
		patterns []string
		wantErr  bool
	}{
		{name: "glob and absolute path", patterns: []string{"results/*.csv", "/tmp/{one,two}.txt"}},
		{name: "empty", patterns: []string{""}, wantErr: true},
		{name: "control character", patterns: []string{"results/\x00.csv"}, wantErr: true},
		{name: "malformed glob", patterns: []string{"results/{one,two.csv"}, wantErr: true},
		{name: "duplicate after cleaning", patterns: []string{"results/file.csv", "results/./file.csv"}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateDeclaredPatterns(test.patterns)
			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateDeclaredPatterns(%q) error = %v, wantErr %t", test.patterns, err, test.wantErr)
			}
		})
	}
}
