package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestCoordinatorOwnershipRoundTripAndVersion(t *testing.T) {
	store := NewStore(0o755, 0o644)
	runDir := t.TempDir()
	owner := model.RunCoordinatorOwnership{
		Version: model.RunCoordinatorOwnershipVersion, RunID: "run-1", Generation: 2,
		Host: "login1", PID: 42, ProcessStart: "123", UpdatedAt: "2026-12-19T00:00:00Z",
	}
	if err := store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadCoordinatorOwnership(runDir)
	if err != nil || got != owner {
		t.Fatalf("coordinator ownership = %+v, %v; want %+v", got, err, owner)
	}
	path := filepath.Join(runDir, RunCoordinatorOwnershipFileName)
	if err := os.WriteFile(path, []byte(`{"version":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadCoordinatorOwnership(runDir); err == nil || !strings.Contains(err.Error(), "unsupported coordinator ownership version 2") {
		t.Fatalf("LoadCoordinatorOwnership of a newer version = %v", err)
	}
}
