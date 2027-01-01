package openedports

import (
	"errors"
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
	for _, step := range []error{store.Opened(8000, "python app.py"), store.Opened(6006, "tensorboard"), store.Opened(8000, ""), store.Opened(6006, "other")} {
		if step != nil {
			t.Fatal(step)
		}
	}
	again, err := For(dir, "host1")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := list(again), []Port{{Port: 8000, Program: "python app.py"}, {Port: 6006, Program: "other"}}; !reflect.DeepEqual(got, want) {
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

	// Add from a few goroutines at once: each addition waits at most lockWait
	// for the others, which a slow machine could exceed with all of them.
	var adding sync.WaitGroup
	slots := make(chan struct{}, 8)
	for port := range Limit + 10 {
		slots <- struct{}{}
		adding.Go(func() {
			defer func() { <-slots }()
			if err := store.Opened(10000+port, ""); err != nil {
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
	if err := store.Opened(1, ""); err == nil || !strings.Contains(err.Error(), "host1.ports.json") {
		t.Errorf("adding to a damaged file: %v", err)
	}
	if _, err := For(dir, "../x"); err == nil {
		t.Error("a host name with a separator was taken")
	}
}

func TestStoreKeepsWhatTheUserSet(t *testing.T) {
	t.Parallel()
	store, err := For(t.TempDir(), "host1")
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []error{
		store.Add(Port{Port: 8888, Name: "notebook", Path: "/lab"}),
		store.Opened(8000, "python"),
		store.Edit(8000, "docs", ""),
		store.Opened(8888, "jupyter-lab"),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	want := []Port{{Port: 8888, Name: "notebook", Path: "/lab", Program: "jupyter-lab"}, {Port: 8000, Name: "docs", Program: "python"}}
	if got, err := store.List(); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ports = %+v, %v, want %+v", got, err, want)
	}
	if err := store.Add(Port{Port: 8000, Name: "other"}); !errors.Is(err, ErrListed) {
		t.Errorf("adding a listed port: %v", err)
	}
	if err := store.Edit(9000, "x", ""); !errors.Is(err, ErrNotListed) {
		t.Errorf("editing an unlisted port: %v", err)
	}
	if got, err := store.List(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("a refused change left %+v, %v", got, err)
	}

	// A full list forgets the first port without a name or path, and none that has one.
	for port := range Limit - 3 {
		if err := store.Add(Port{Port: 10000 + port, Path: "/x"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, port := range []int{7001, 7002} {
		if err := store.Opened(port, ""); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.List()
	if err != nil || len(got) != Limit || got[0].Port != 8888 || got[1].Port != 8000 || got[Limit-1].Port != 7002 || got[Limit-2].Port == 7001 {
		t.Fatalf("a full list = %+v, %v", got, err)
	}
	if err := store.Edit(7002, "last", ""); err != nil {
		t.Fatal(err)
	}
	if err := store.Opened(7003, ""); !errors.Is(err, ErrFull) {
		t.Errorf("opening with every port named: %v", err)
	}
}
