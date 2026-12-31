package notificationlog

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestBellsMuteABasedirOrOneProject(t *testing.T) {
	log := Open(t.TempDir())
	if _, err := log.SetBells([]Bell{{BaseDir: "/a", Off: true}, {BaseDir: "/b", Project: "p", Off: true}}); err != nil {
		t.Fatal(err)
	}
	muted, err := log.Muted()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		baseDir, project string
		want             bool
	}{
		{"/a", "p", true}, {"/a", "", true}, {"/a/", "q", true},
		{"/b", "p", true}, {"/b", "q", false}, {"/b", "", false}, {"/c", "p", false},
	} {
		if got := muted.Mutes(test.baseDir, test.project); got != test.want {
			t.Errorf("Mutes(%q, %q) = %v, want %v", test.baseDir, test.project, got, test.want)
		}
	}
	// A project keeps its own bell while its basedir's is switched.
	if muted, err = log.SetBells([]Bell{{BaseDir: "/b", Off: true}}); err != nil {
		t.Fatal(err)
	}
	if muted, err = log.SetBells([]Bell{{BaseDir: "/b"}, {BaseDir: "/a"}}); err != nil {
		t.Fatal(err)
	}
	if muted.Mutes("/a", "p") || !muted.Mutes("/b", "p") || muted.Mutes("/b", "q") {
		t.Fatalf("after turning the basedirs on = %+v", muted)
	}
	if err := log.ForgetProject("/b", "p"); err != nil {
		t.Fatal(err)
	}
	if muted, err = log.Muted(); err != nil || muted.Mutes("/b", "p") {
		t.Fatalf("a deleted project is still muted: %+v, %v", muted, err)
	}
}

func TestSetBellsRefusesInvalidNamesAndUnreadableFile(t *testing.T) {
	masterDir := t.TempDir()
	log := Open(masterDir)
	for _, bell := range []Bell{{BaseDir: "relative", Off: true}, {BaseDir: "/a", Project: "../x", Off: true}} {
		if _, err := log.SetBells([]Bell{bell}); err == nil {
			t.Errorf("SetBells(%+v) succeeded", bell)
		}
	}
	path := filepath.Join(masterDir, "notifications", mutedFileName)
	for _, content := range []string{"{", `{"schema_version": 2}`} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := log.Muted(); err == nil {
			t.Errorf("Muted read %s", content)
		}
		if _, err := log.SetBells([]Bell{{BaseDir: "/a", Off: true}}); err == nil {
			t.Errorf("SetBells replaced %s", content)
		}
	}
}

func TestSetBellsKeepsConcurrentChanges(t *testing.T) {
	masterDir := t.TempDir()
	var group sync.WaitGroup
	for index := range 20 {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := Open(masterDir).SetBells([]Bell{{BaseDir: "/a", Project: fmt.Sprintf("p%d", index), Off: true}}); err != nil {
				t.Error(err)
			}
		}()
	}
	group.Wait()
	if muted, err := Open(masterDir).Muted(); err != nil || len(muted.Projects["/a"]) != 20 {
		t.Fatalf("muted = %+v, %v", muted, err)
	}
}
