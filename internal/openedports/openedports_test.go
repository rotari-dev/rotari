package openedports

import (
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestStoreKeepsPortsUntilRemoved(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store, err := For(dir, "host1")
	if err != nil {
		t.Fatal(err)
	}
	list := func(store Store) []Port {
		t.Helper()
		ports, err := store.List()
		if err != nil {
			t.Fatal(err)
		}
		return ports
	}
	if ports := list(store); len(ports) != 0 {
		t.Fatalf("a new store has %+v", ports)
	}
	for _, step := range []error{store.Add(8000, "python app.py"), store.Add(6006, "tensorboard"), store.Add(8000, ""), store.Add(6006, "other")} {
		if step != nil {
			t.Fatal(step)
		}
	}
	again, err := For(dir, "host1")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := list(again), []Port{{8000, "python app.py"}, {6006, "other"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ports = %+v, want %+v", got, want)
	}
	if other, err := For(dir, "host2"); err != nil || len(list(other)) != 0 {
		t.Errorf("another host has ports, or %v", err)
	}
	if err := again.Remove(8000); err != nil {
		t.Fatal(err)
	}
	if got := list(store); len(got) != 1 || got[0].Port != 6006 {
		t.Fatalf("after a removal: %+v", got)
	}
	if info, err := os.Stat(store.path()); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the file is %v, %v", info, err)
	}

	var adding sync.WaitGroup
	for port := range Limit + 10 {
		adding.Go(func() {
			if err := store.Add(10000+port, ""); err != nil {
				t.Error(err)
			}
		})
	}
	adding.Wait()
	if got := list(store); len(got) != Limit {
		t.Errorf("%d ports are kept, want %d", len(got), Limit)
	}

	if err := os.WriteFile(store.path(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Add(1, ""); err == nil || !strings.Contains(err.Error(), "host1.ports.json") {
		t.Errorf("adding to a damaged file: %v", err)
	}
	if _, err := For(dir, "../x"); err == nil {
		t.Error("a host name with a separator was taken")
	}
}
