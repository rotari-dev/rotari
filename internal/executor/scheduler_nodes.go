package executor

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// ListNodes lists, for the scheduler of executorName, the nodes of group (a
// Slurm partition, or a PBS, LSF, or Grid Engine queue), or the named
// hosts, with their state, in name order. A named host the scheduler does
// not report is returned with the state "unknown" and is not usable.
func ListNodes(executorName, group string, hosts []string) ([]NodeState, error) {
	switch {
	case group != "" && len(hosts) > 0:
		return nil, fmt.Errorf("give a %s or hosts, not both", groupNoun(executorName))
	case group == "" && len(hosts) == 0:
		return nil, fmt.Errorf("give a %s or hosts", groupNoun(executorName))
	}
	var nodes map[string]NodeState
	var err error
	switch executorName {
	case "slurm":
		return SlurmNodes(group, hosts)
	case "pbs":
		nodes, err = pbsNodes(group)
	case "lsf":
		nodes, err = lsfNodes(group)
	case "sge":
		nodes, err = sgeNodes(group)
	case "condor":
		if group != "" {
			return nil, errors.New("HTCondor has no queues that list hosts; give hosts")
		}
		nodes, err = condorNodes()
	default:
		return nil, fmt.Errorf("the %s executor has no scheduler that lists nodes", executorName)
	}
	if err != nil {
		return nil, err
	}
	return namedNodes(nodes, hosts), nil
}

func groupNoun(executorName string) string {
	if executorName == "slurm" {
		return "partition"
	}
	return "queue"
}

// namedNodes is nodes in name order, or only the named hosts, unknown ones
// as such.
func namedNodes(nodes map[string]NodeState, hosts []string) []NodeState {
	if len(hosts) > 0 {
		named := map[string]NodeState{}
		for _, host := range hosts {
			node, ok := nodes[host]
			if !ok {
				node = NodeState{Name: host, State: "unknown"}
			}
			named[host] = node
		}
		nodes = named
	}
	listed := make([]NodeState, 0, len(nodes))
	for _, node := range nodes {
		listed = append(listed, node)
	}
	sort.Slice(listed, func(i, j int) bool { return listed[i].Name < listed[j].Name })
	return listed
}

// pbsUsableStates are the pbsnodes states of a node that takes jobs; a node
// in several states takes them only if each does.
var pbsUsableStates = map[string]bool{"free": true, "job-busy": true, "job-exclusive": true, "resv-exclusive": true, "job-sharing": true}

// pbsNodes lists the nodes `pbsnodes -a` reports, only those tied to queue
// (by their queue attribute or resources_available.Qlist) when it is given.
func pbsNodes(queue string) (map[string]NodeState, error) {
	output, err := runPBSCommand("pbsnodes", "-a")
	if err != nil {
		return nil, SchedulerCommandHint("pbsnodes", output, err)
	}
	nodes := parsePBSNodes(string(output), queue)
	if queue != "" && len(nodes) == 0 {
		return nil, fmt.Errorf("pbsnodes ties no node to queue %q (by its queue attribute or resources_available.Qlist); name the hosts with --hosts", queue)
	}
	return nodes, nil
}

// parsePBSNodes reads `pbsnodes -a`: a node's name on a line of its own,
// then its indented "key = value" attributes, then a blank line.
func parsePBSNodes(output, queue string) map[string]NodeState {
	nodes := map[string]NodeState{}
	var name, state string
	var queues []string
	flush := func() {
		if name != "" && (queue == "" || slices.Contains(queues, queue)) {
			usable := state != ""
			for _, part := range strings.Split(state, ",") {
				usable = usable && pbsUsableStates[strings.TrimSpace(part)]
			}
			nodes[name] = NodeState{Name: name, State: schedulerSafeText(state), Usable: usable}
		}
		name, state, queues = "", "", nil
	}
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.TrimSpace(line) == "":
			flush()
		case line[0] != ' ' && line[0] != '\t':
			flush()
			name = schedulerSafeText(strings.TrimSpace(line))
		default:
			key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
			if !ok {
				continue
			}
			key, value = strings.TrimSpace(key), strings.TrimSpace(value)
			switch key {
			case "state":
				state = strings.ToLower(value)
			case "queue", "resources_available.Qlist":
				for _, item := range strings.Split(value, ",") {
					queues = append(queues, strings.TrimSpace(item))
				}
			}
		}
	}
	flush()
	return nodes
}

// lsfUsableStates are the bhosts statuses of a host that takes jobs, or
// will once its running jobs end.
var lsfUsableStates = map[string]bool{"ok": true, "closed_full": true, "closed_excl": true}

// lsfNodes lists the hosts `bhosts -w` reports, only those queue uses (the
// HOSTS of `bqueues -l`) when it is given.
func lsfNodes(queue string) (map[string]NodeState, error) {
	output, err := runLSFCommand("bhosts", "-w")
	if err != nil {
		return nil, SchedulerCommandHint("bhosts", output, err)
	}
	nodes := parseLSFHosts(string(output))
	if queue == "" {
		return nodes, nil
	}
	output, err = runLSFCommand("bqueues", "-l", queue)
	if err != nil {
		return nil, SchedulerCommandHint("bqueues", output, err)
	}
	names, groups, excluded, all := parseLSFQueueHosts(string(output))
	for _, group := range groups {
		output, err := runLSFCommand("bmgroup", "-w", "-r", group)
		if err != nil {
			return nil, SchedulerCommandHint("bmgroup", output, err)
		}
		names = append(names, parseLSFGroup(string(output), group)...)
	}
	if !all {
		used := map[string]NodeState{}
		for _, name := range names {
			if node, ok := nodes[name]; ok {
				used[name] = node
			} else {
				used[name] = NodeState{Name: name, State: "unknown"}
			}
		}
		nodes = used
	}
	for _, name := range excluded {
		delete(nodes, name)
	}
	if len(nodes) == 0 {
		return nil, fmt.Errorf("bqueues lists no host of queue %q", queue)
	}
	return nodes, nil
}

// parseLSFHosts reads `bhosts -w`: a header, then HOST_NAME and STATUS
// first on each line.
func parseLSFHosts(output string) map[string]NodeState {
	nodes := map[string]NodeState{}
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 || fields[0] == "HOST_NAME" {
			continue
		}
		state := strings.ToLower(fields[1])
		name := schedulerSafeText(fields[0])
		nodes[name] = NodeState{Name: name, State: schedulerSafeText(state), Usable: lsfUsableStates[state]}
	}
	return nodes
}

// parseLSFQueueHosts reads the HOSTS: line of `bqueues -l`: host names,
// host groups (ending in "/"), exclusions ("~NAME"), a preference suffix
// ("+N"), and all, allremote, or others for every host.
func parseLSFQueueHosts(output string) (names, groups, excluded []string, all bool) {
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		rest, ok := strings.CutPrefix(line, "HOSTS:")
		if !ok {
			continue
		}
		for _, token := range strings.Fields(rest) {
			exclude := strings.HasPrefix(token, "~")
			token = strings.TrimPrefix(token, "~")
			if base, _, found := strings.Cut(token, "+"); found {
				token = base
			}
			switch {
			case token == "all" || token == "allremote" || token == "others":
				all = true
			case strings.HasSuffix(token, "/"):
				if !exclude {
					groups = append(groups, strings.TrimSuffix(token, "/"))
				}
			case exclude:
				excluded = append(excluded, token)
			case token != "":
				names = append(names, token)
			}
		}
	}
	return names, groups, excluded, all
}

// parseLSFGroup reads the hosts of group from `bmgroup -w -r`.
func parseLSFGroup(output, group string) []string {
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) > 1 && fields[0] == group {
			var names []string
			for _, name := range fields[1:] {
				if name = strings.TrimSuffix(name, "/"); name != "" {
					names = append(names, name)
				}
			}
			return names
		}
	}
	return nil
}

// sgeNodes lists the hosts of the queue instances `qstat -f` reports, of
// queue only when it is given; a host is usable if one of its instances is.
func sgeNodes(queue string) (map[string]NodeState, error) {
	args := []string{"-f"}
	if queue != "" {
		args = append(args, "-q", queue)
	}
	output, err := runSGECommand("qstat", args...)
	if err != nil {
		return nil, SchedulerCommandHint("qstat", output, err)
	}
	nodes := parseSGEInstances(string(output), queue)
	if queue != "" && len(nodes) == 0 {
		return nil, fmt.Errorf("qstat lists no instance of queue %q", queue)
	}
	return nodes, nil
}

// parseSGEInstances reads the queue instance lines of `qstat -f`:
// QUEUE@HOST, type, slots, load, architecture, and its state letters, if
// any. An instance with none, or only "a" (load alarm), takes jobs.
func parseSGEInstances(output, queue string) map[string]NodeState {
	nodes := map[string]NodeState{}
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 5 {
			continue
		}
		name, host, ok := strings.Cut(fields[0], "@")
		if !ok || host == "" || (queue != "" && name != queue) {
			continue
		}
		state := ""
		if len(fields) > 5 {
			state = fields[5]
		}
		usable := strings.Trim(state, "a") == ""
		host = schedulerSafeText(host)
		if previous, seen := nodes[host]; seen && previous.Usable {
			continue
		}
		label := state
		if label == "" {
			label = "ok"
		}
		nodes[host] = NodeState{Name: host, State: schedulerSafeText(label), Usable: usable}
	}
	return nodes
}

// condorUsableStates are the condor_status states of a slot that takes jobs,
// or will once its running jobs end; Owner and Drained slots do not.
var condorUsableStates = map[string]bool{"unclaimed": true, "claimed": true, "matched": true, "preempting": true, "backfill": true}

// condorNodes lists the machines `condor_status` reports.
func condorNodes() (map[string]NodeState, error) {
	output, err := runCondorCommand("condor_status", "-json", "-attributes", "Machine,State,Offline")
	if err != nil {
		return nil, SchedulerCommandHint("condor_status", output, err)
	}
	return parseCondorMachines(output)
}

// parseCondorMachines reads one ad per slot; a machine is usable if one of
// its slots is. An offline ad stands for a machine that is powered down.
func parseCondorMachines(output []byte) (map[string]NodeState, error) {
	nodes := map[string]NodeState{}
	if len(bytes.TrimSpace(output)) == 0 {
		return nodes, nil
	}
	var slots []struct {
		Machine string `json:"Machine"`
		State   string `json:"State"`
		Offline bool   `json:"Offline"`
	}
	if err := json.Unmarshal(output, &slots); err != nil {
		return nil, fmt.Errorf("parse condor_status JSON: %w", err)
	}
	for _, slot := range slots {
		name, state := schedulerSafeText(slot.Machine), strings.ToLower(schedulerSafeText(slot.State))
		if slot.Offline {
			state = "offline"
		}
		if name == "" || nodes[name].Usable {
			continue
		}
		nodes[name] = NodeState{Name: name, State: state, Usable: condorUsableStates[state]}
	}
	return nodes, nil
}
