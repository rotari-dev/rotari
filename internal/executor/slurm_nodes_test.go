package executor

import (
	"reflect"
	"testing"
)

// sinfo's lines become nodes; a node listed in several partitions is
// usable if one line says so, and a state with a suffix is not usable.
func TestParseSlurmNodes(t *testing.T) {
	nodes := parseSlurmNodes("gpu01|idle\ngpu02|drain\ngpu02|mix\ngpu03|idle*\ngpu04|IDLE~\n\nbad line\ngpu05|alloc\n")
	want := map[string]NodeState{
		"gpu01": {Name: "gpu01", State: "idle", Usable: true},
		"gpu02": {Name: "gpu02", State: "mix", Usable: true},
		"gpu03": {Name: "gpu03", State: "idle*"},
		"gpu04": {Name: "gpu04", State: "idle~"},
		"gpu05": {Name: "gpu05", State: "alloc", Usable: true},
	}
	if !reflect.DeepEqual(nodes, want) {
		t.Errorf("nodes = %+v, want %+v", nodes, want)
	}
}
