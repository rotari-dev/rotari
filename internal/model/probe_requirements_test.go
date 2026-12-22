package model

import "testing"

func TestParseSize(t *testing.T) {
	for text, want := range map[string]uint64{
		"1024": 1024, "50G": 50 << 30, "50g": 50 << 30, "512M": 512 << 20, "2T": 2 << 40,
		"4KiB": 4 << 10, "4KB": 4 << 10, "1P": 1 << 50, " 8G ": 8 << 30, "100B": 100,
	} {
		if got, err := ParseSize(text); err != nil || got != want {
			t.Errorf("ParseSize(%q) = %d, %v, want %d", text, got, err, want)
		}
	}
	for _, text := range []string{"", "G", "1.5G", "-1G", "50X", "18446744073709551615K", "ten"} {
		if _, err := ParseSize(text); err == nil {
			t.Errorf("ParseSize(%q) succeeded, want an error", text)
		}
	}
}

func TestParseFreeRequirement(t *testing.T) {
	got, err := ParseFreeRequirement("/data/a=b=1G")
	if err != nil || got.Dir != "/data/a=b" || got.Bytes != 1<<30 {
		t.Errorf("ParseFreeRequirement = %+v, %v", got, err)
	}
	for _, text := range []string{"/scratch", "=1G", "/scratch=", "/a\nb=1G", "/scratch=lots"} {
		if _, err := ParseFreeRequirement(text); err == nil {
			t.Errorf("ParseFreeRequirement(%q) succeeded, want an error", text)
		}
	}
}

func TestValidateProbeRequirements(t *testing.T) {
	one, negative, many := 1, -1, MaxRequireCount+1
	if err := ValidateProbeRequirements(&one, []string{"/scratch=1G", "tmp=10M"}); err != nil {
		t.Errorf("valid requirements refused: %v", err)
	}
	for _, test := range []struct {
		gpus *int
		free []string
	}{
		{&negative, nil},
		{&many, nil},
		{nil, []string{"/scratch"}},
		{nil, []string{"/scratch=1G", "/scratch=2G"}},
		{nil, []string{"=1G"}},
	} {
		if err := ValidateProbeRequirements(test.gpus, test.free); err == nil {
			t.Errorf("ValidateProbeRequirements(%v, %q) succeeded, want an error", test.gpus, test.free)
		}
	}
}

func TestUnmetRequirementScopeReadsTheNote(t *testing.T) {
	for _, test := range []struct{ text, want string }{
		{"requirement not met on n1: gpus >= 2: 1 usable" + UnmetAllocationNote(1), UnmetScopeAllocation},
		{"gpus >= 2: 0 usable" + UnmetAllocationNote(0) + "\n", UnmetScopeAllocation},
		{"free /data >= 1 PiB: 9 TiB free" + UnmetSharedNote("nfs"), UnmetScopeShared},
		{"gpus >= 2: 1 usable", ""},
		{"free /odd (a shared x file system, the same on every node) >= 1 GiB: missing: no such file", ""},
		{"gpus >= 2: 1 usable (something else, the same on every node)", ""},
		{"", ""},
	} {
		if got := UnmetRequirementScope(test.text); got != test.want {
			t.Errorf("UnmetRequirementScope(%q) = %q, want %q", test.text, got, test.want)
		}
	}
	if note := UnmetAllocationNote(1); note != " (the job's allocation has 1 GPU, the same on every node)" {
		t.Errorf("UnmetAllocationNote(1) = %q", note)
	}
}
