package executor

import (
	"bufio"
	"fmt"
	"sort"
	"strings"
)

// NodeState is one node as the scheduler reports it, and whether a job can
// be sent to it now.
type NodeState struct {
	Name  string `json:"host"`
	State string `json:"state"`
	// Usable is false for a node that is down, drained, draining, failing,
	// in maintenance, powered down, not responding, or in any other state
	// than idle, mixed, allocated, completing, or planned.
	Usable bool `json:"-"`
	// Partition is the partition a Slurm job for a named host must ask for:
	// the first available one sinfo lists it in, "" when the host is in the
	// default partition, which a job without --partition goes to.
	Partition string `json:"-"`
}

// slurmUsableStates are the sinfo short states of a node that takes jobs.
// A state with a suffix (such as "idle*", not responding, or "idle~",
// powered down) is not usable.
var slurmUsableStates = map[string]bool{
	"idle": true, "mix": true, "mixed": true, "alloc": true, "allocated": true,
	"comp": true, "completing": true, "plnd": true, "planned": true,
}

// SlurmNodes lists the nodes of partition, or the named hosts, with their
// state, as sinfo reports them, in name order. A host sinfo does not report
// is returned with the state "unknown" and is not usable. A named host
// outside the default partition is returned with one that has it.
func SlurmNodes(partition string, hosts []string) ([]NodeState, error) {
	args := []string{"--Node", "--noheader", "--format=%N|%t|%P|%a"}
	switch {
	case partition != "" && len(hosts) > 0:
		return nil, fmt.Errorf("give a partition or hosts, not both")
	case partition != "":
		args = append(args, "--partition="+partition)
	case len(hosts) > 0:
		args = append(args, "--nodes="+strings.Join(hosts, ","))
	default:
		return nil, fmt.Errorf("give a partition or hosts")
	}
	output, err := runSlurmCommand("sinfo", args...)
	if err != nil {
		return nil, SchedulerCommandHint("sinfo", output, err)
	}
	nodes := parseSlurmNodes(string(output))
	if len(hosts) > 0 {
		for _, host := range hosts {
			if _, ok := nodes[host]; !ok {
				nodes[host] = NodeState{Name: host, State: "unknown"}
			}
		}
		for name, partition := range parseSlurmPartitions(string(output)) {
			node := nodes[name]
			node.Partition = partition
			nodes[name] = node
		}
	}
	if partition != "" && len(nodes) == 0 {
		return nil, fmt.Errorf("sinfo lists no node in partition %q", partition)
	}
	listed := make([]NodeState, 0, len(nodes))
	for _, node := range nodes {
		listed = append(listed, node)
	}
	sort.Slice(listed, func(i, j int) bool { return listed[i].Name < listed[j].Name })
	return listed, nil
}

// parseSlurmNodes reads the node and state of sinfo's
// "NODE|STATE|PARTITION|AVAILABILITY" lines. A node listed more than
// once (in several partitions) is usable if one line says so.
func parseSlurmNodes(output string) map[string]NodeState {
	nodes := map[string]NodeState{}
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		name, rest, ok := strings.Cut(strings.TrimSpace(scanner.Text()), "|")
		state, _, _ := strings.Cut(rest, "|")
		name, state = strings.TrimSpace(name), strings.ToLower(strings.TrimSpace(state))
		if !ok || name == "" {
			continue
		}
		node := NodeState{Name: schedulerSafeText(name), State: schedulerSafeText(state), Usable: slurmUsableStates[state]}
		if previous, seen := nodes[node.Name]; seen && previous.Usable {
			continue
		}
		nodes[node.Name] = node
	}
	return nodes
}

// parseSlurmPartitions gives, for each node of sinfo's
// "NODE|STATE|PARTITION|AVAILABILITY" lines, the partition to name in a job
// for it (NodeState.Partition). sinfo marks the default partition with "*";
// one that is not up takes no jobs and is passed over.
func parseSlurmPartitions(output string) map[string]string {
	partitions := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		fields := strings.Split(strings.TrimSpace(scanner.Text()), "|")
		if len(fields) != 4 || strings.TrimSpace(fields[3]) != "up" {
			continue
		}
		name := schedulerSafeText(strings.TrimSpace(fields[0]))
		partition, isDefault := strings.CutSuffix(schedulerSafeText(strings.TrimSpace(fields[2])), "*")
		if isDefault {
			partition = ""
		}
		if _, seen := partitions[name]; !seen || isDefault {
			partitions[name] = partition
		}
	}
	return partitions
}
