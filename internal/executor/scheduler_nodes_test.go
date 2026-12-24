package executor

import (
	"reflect"
	"testing"
)

func TestParsePBSNodesReadsStatesAndQueues(t *testing.T) {
	output := `node01
     Mom = node01.example
     state = free
     resources_available.Qlist = gpu,cpu

node02
     state = job-busy
     queue = gpu

node03
     state = offline,down
     resources_available.Qlist = gpu

node04
     state = free
`
	all := parsePBSNodes(output, "")
	want := map[string]NodeState{
		"node01": {Name: "node01", State: "free", Usable: true},
		"node02": {Name: "node02", State: "job-busy", Usable: true},
		"node03": {Name: "node03", State: "offline,down"},
		"node04": {Name: "node04", State: "free", Usable: true},
	}
	if !reflect.DeepEqual(all, want) {
		t.Errorf("all nodes = %+v, want %+v", all, want)
	}
	gpu := parsePBSNodes(output, "gpu")
	if len(gpu) != 3 || gpu["node04"].Name != "" {
		t.Errorf("queue gpu = %+v, want node01 to node03", gpu)
	}
	if cpu := parsePBSNodes(output, "cpu"); len(cpu) != 1 || !cpu["node01"].Usable {
		t.Errorf("queue cpu = %+v, want node01", cpu)
	}
}

func TestParseLSFHostsAndQueueHosts(t *testing.T) {
	hosts := parseLSFHosts(`HOST_NAME          STATUS       JL/U    MAX  NJOBS    RUN  SSUSP  USUSP    RSV
hostA              ok              -      8      0      0      0      0      0
hostB              closed_Full     -      8      8      8      0      0      0
hostC              unavail         -      8      0      0      0      0      0
hostD              closed_Adm      -      8      0      0      0      0      0
`)
	usable := map[string]bool{}
	for name, node := range hosts {
		usable[name] = node.Usable
	}
	if want := map[string]bool{"hostA": true, "hostB": true, "hostC": false, "hostD": false}; !reflect.DeepEqual(usable, want) {
		t.Errorf("usable = %v, want %v", usable, want)
	}
	names, groups, excluded, all := parseLSFQueueHosts(`QUEUE: gpu
  -- GPU jobs

HOSTS:  hostA+2 gpugroup/ ~hostD
`)
	if !reflect.DeepEqual(names, []string{"hostA"}) || !reflect.DeepEqual(groups, []string{"gpugroup"}) || !reflect.DeepEqual(excluded, []string{"hostD"}) || all {
		t.Errorf("queue hosts = %v %v %v %v", names, groups, excluded, all)
	}
	if _, _, _, all := parseLSFQueueHosts("HOSTS:  all\n"); !all {
		t.Error("HOSTS: all is not every host")
	}
	if got := parseLSFGroup("GROUP_NAME    HOSTS\ngpugroup     hostB hostC\n", "gpugroup"); !reflect.DeepEqual(got, []string{"hostB", "hostC"}) {
		t.Errorf("group = %v", got)
	}
}

func TestParseSGEInstances(t *testing.T) {
	output := `queuename                      qtype resv/used/tot. load_avg arch          states
---------------------------------------------------------------------------------
all.q@node01                   BIP   0/0/8          0.01     lx-amd64
---------------------------------------------------------------------------------
all.q@node02                   BIP   0/0/8          -NA-     lx-amd64      au
---------------------------------------------------------------------------------
gpu.q@node02                   BIP   0/0/8          0.01     lx-amd64      d
---------------------------------------------------------------------------------
gpu.q@node03                   BIP   0/8/8          9.00     lx-amd64      a
`
	all := parseSGEInstances(output, "")
	want := map[string]NodeState{
		"node01": {Name: "node01", State: "ok", Usable: true},
		"node02": {Name: "node02", State: "d"},
		"node03": {Name: "node03", State: "a", Usable: true},
	}
	if !reflect.DeepEqual(all, want) {
		t.Errorf("instances = %+v, want %+v", all, want)
	}
	if gpu := parseSGEInstances(output, "gpu.q"); len(gpu) != 2 || gpu["node02"].Usable || !gpu["node03"].Usable {
		t.Errorf("gpu.q = %+v", gpu)
	}
}
