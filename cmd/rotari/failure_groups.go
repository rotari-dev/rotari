package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/state"
)

const (
	// failureMemberLimit caps the jobs listed for one cause.
	failureMemberLimit = 10
	// failureEvidenceLimit caps the characters of a cause's example line.
	failureEvidenceLimit = 160
)

// runFailureGroups groups the failed jobs of runID by cause. A non-nil
// selected keeps only the jobs it names, so the groups match a filtered
// table.
func runFailureGroups(paths state.ProjectPaths, runID string, selected map[string]bool) ([]runlineage.FailureGroup, error) {
	run, err := runview.LoadRun(paths, runID, jsonStore())
	if err != nil {
		return nil, err
	}
	if selected != nil {
		jobs := run.Jobs[:0]
		for _, job := range run.Jobs {
			if selected[job.Spec.ID] {
				jobs = append(jobs, job)
			}
		}
		run.Jobs = jobs
	}
	return runlineage.FailureGroups(run), nil
}

// writeFailureGroups prints one entry per cause: its count, exit codes, and
// jobs, the first job's evidence and how to show that job, and the cause's
// suggestion.
func writeFailureGroups(writer io.Writer, groups []runlineage.FailureGroup, retryHint func(runlineage.FailureGroup) string) {
	if len(groups) == 0 {
		return
	}
	fmt.Fprintln(writer, cyan("Failures by cause:"))
	for _, group := range groups {
		count := strconv.Itoa(group.Count)
		if group.Carried > 0 {
			count += fmt.Sprintf(" (%d carried)", group.Carried)
		}
		exitCodes := make([]string, 0, len(group.ExitCodes))
		for _, code := range group.ExitCodes {
			exitCodes = append(exitCodes, strconv.Itoa(code))
		}
		fmt.Fprintf(writer, "  %s %s (exit %s): %s\n", count, red(group.Cause), strings.Join(exitCodes, ","), failureMemberLabels(group.Jobs, failureMemberLimit))
		if hosts := failureHostsText(group.Hosts); hosts != "" {
			fmt.Fprintf(writer, "    hosts: %s\n", hosts)
		}
		if labels := failureLabelsText(group.Jobs); labels != "" {
			fmt.Fprintf(writer, "    labels: %s\n", labels)
		}
		if group.Example.Evidence != "" {
			fmt.Fprintf(writer, "    e.g. %s\n", truncateText(group.Example.Evidence, failureEvidenceLimit))
		}
		if group.Example.AttemptID != "" {
			fmt.Fprintf(writer, "    show: rotari show -j %s\n", group.Example.AttemptID)
		}
		if group.Suggestion != "" {
			fmt.Fprintf(writer, "    fix: %s\n", group.Suggestion)
		}
		if retryHint != nil {
			if hint := retryHint(group); hint != "" {
				fmt.Fprintf(writer, "    retry: %s\n", hint)
			}
		}
	}
}

// failureHostLimit caps the hosts listed for one cause.
const failureHostLimit = 5

// failureHostsText lists a group's hosts with their failure counts, such as
// "gpu12 ×5, gpu07 ×1", and counts the hosts beyond failureHostLimit.
func failureHostsText(hosts []runlineage.HostCount) string {
	parts := make([]string, 0, min(len(hosts), failureHostLimit)+1)
	for index, host := range hosts {
		if index == failureHostLimit {
			parts = append(parts, fmt.Sprintf("+%d more", len(hosts)-failureHostLimit))
			break
		}
		parts = append(parts, fmt.Sprintf("%s ×%d", host.Host, host.Count))
	}
	return strings.Join(parts, ", ")
}

// failureMemberLabels lists up to limit jobs, joining consecutive tasks of
// one array as name[1,2,3], and counts the rest.
func failureMemberLabels(members []runlineage.FailureMember, limit int) string {
	labels := make([]string, 0)
	shown := 0
	for index := 0; index < len(members) && shown < limit; {
		member := members[index]
		if member.ArrayTaskID == nil {
			labels = append(labels, firstNonEmpty(member.Name, member.ID))
			shown++
			index++
			continue
		}
		base := arrayBaseLabel(member)
		tasks := make([]string, 0)
		for ; index < len(members) && shown < limit && members[index].ArrayTaskID != nil && arrayBaseLabel(members[index]) == base; index++ {
			tasks = append(tasks, strconv.Itoa(*members[index].ArrayTaskID))
			shown++
		}
		labels = append(labels, fmt.Sprintf("%s[%s]", base, strings.Join(tasks, ",")))
	}
	text := strings.Join(labels, " ")
	if rest := len(members) - shown; rest > 0 {
		text += fmt.Sprintf(" +%d more", rest)
	}
	return text
}

// arrayBaseLabel names the array an array task belongs to: its job name
// without the "[N]" task suffix, or for an unnamed array its job ID without
// the "-N" suffix.
func arrayBaseLabel(member runlineage.FailureMember) string {
	task := strconv.Itoa(*member.ArrayTaskID)
	if member.Name != "" {
		return strings.TrimSuffix(member.Name, "["+task+"]")
	}
	return strings.TrimSuffix(member.ID, "-"+task)
}

// truncateText shortens text to limit characters, marking the cut.
func truncateText(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-3]) + "..."
}

// failureRetryHints returns, for runID, a function that gives the command
// that previews a retry of one failure group's jobs, as printed: it selects
// them by --filter-failure-cause, which classifies each job as the groups
// do. retry acts on a project's last run, so it returns nil unless runID is
// the project's last run and has finished.
func failureRetryHints(paths state.ProjectPaths, runID string) func(runlineage.FailureGroup) string {
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil || meta.LastRunID != runID {
		return nil
	}
	if phase, err := project.RunPhaseOf(paths, runID); err != nil || phase != project.RunPhaseFinished {
		return nil
	}
	target := "rotari retry " + hintLocation(paths)
	return func(group runlineage.FailureGroup) string {
		return fmt.Sprintf("%s --filter-failure-cause %s --dry-run", target, executor.ShellQuote(group.Cause))
	}
}

// failureLabelLimit caps the labeled members listed for one cause.
const failureLabelLimit = 3

// failureLabelsText lists the labels of a group's labeled members, each
// after the member it belongs to, such as "asr[18] session=S03 group=18",
// and counts the labeled members beyond failureLabelLimit.
func failureLabelsText(members []runlineage.FailureMember) string {
	parts := make([]string, 0, failureLabelLimit+1)
	labeled := 0
	for _, member := range members {
		label := member.Label
		if member.LabelError != "" {
			label = "(unreadable)"
		}
		if label == "" {
			continue
		}
		labeled++
		if labeled > failureLabelLimit {
			continue
		}
		parts = append(parts, failureMemberLabels([]runlineage.FailureMember{member}, 1)+" "+label)
	}
	if labeled > failureLabelLimit {
		parts = append(parts, fmt.Sprintf("+%d more", labeled-failureLabelLimit))
	}
	return strings.Join(parts, "; ")
}

// nodeFailureLimit caps the hosts listed under "Failures by node:".
const nodeFailureLimit = 10

// writeNodeFailures prints, per host where jobs failed, how the run's jobs
// ended there, the host's suggestion and how busy it was, from hints the commands that keep the
// host's failed jobs off it, and the command that probes a suggested host
// now, recorded in baseDir, whatever became of the run since.
func writeNodeFailures(writer io.Writer, baseDir string, nodes []runlineage.NodeFailure, hints func(runlineage.NodeFailure) []string) {
	if len(nodes) == 0 {
		return
	}
	fmt.Fprintln(writer, cyan("Failures by node:"))
	for index, node := range nodes {
		if index == nodeFailureLimit {
			fmt.Fprintf(writer, "  +%d more hosts\n", len(nodes)-nodeFailureLimit)
			break
		}
		line := fmt.Sprintf("  %s: %d failed (%d within %ds), %d succeeded", node.Host, node.Failed, node.QuickFailed, int(runlineage.QuickFailure.Seconds()), node.Succeeded)
		if node.Running > 0 {
			line += fmt.Sprintf(", %d running", node.Running)
		}
		fmt.Fprintln(writer, line)
		if node.Suggestion != "" {
			fmt.Fprintf(writer, "    fix: %s\n", node.Suggestion)
		}
		if node.HighestLoad != nil {
			fmt.Fprintf(writer, "    at its busiest failure: %s\n", node.HighestLoad)
		}
		writeGPUFault(writer, "    ", node.GPUFault)
		if hints != nil {
			for _, hint := range hints(node) {
				fmt.Fprintf(writer, "    %s\n", hint)
			}
		}
		if node.ProbeTarget != nil && !node.ProbeTarget.HostUnconfirmed {
			fmt.Fprintf(writer, "    probe: %s\n", probeTargetHint(baseDir, *node.ProbeTarget))
			writeProbeNotChecked(writer, "    ", *node.ProbeTarget)
		}
	}
}

// writeGPUFault prints the log line that shows a fault of the host's GPU.
func writeGPUFault(writer io.Writer, indent string, fault *runlineage.GPUFault) {
	if fault != nil {
		fmt.Fprintf(writer, "%sGPU fault in the log of job %s: %s\n", indent, fault.JobID, jobstatus.SanitizeText(fault.Evidence, 200))
	}
}

// writeProbeNotChecked names, under a probe command, why jobs failed that the
// probe does not look at.
func writeProbeNotChecked(writer io.Writer, indent string, target runlineage.ProbeTarget) {
	if len(target.NotChecked) == 0 {
		return
	}
	causes := make([]string, 0, len(target.NotChecked))
	for _, cause := range target.NotChecked {
		causes = append(causes, jobstatus.SanitizeText(cause, 200))
	}
	fmt.Fprintf(writer, "%snot checked: %s\n", indent, strings.Join(causes, ", "))
}

// nodeFailureHints returns, for runID, a function that gives the commands
// that run a suggested host's failed jobs again with its exclude option:
// while the run is active, resubmit, which adds the option to every selected
// job; once it has finished as the project's last run, a retry preview, for
// jobs without their own executor options, which the retry's option does not
// reach. It returns nil when neither applies.
func nodeFailureHints(paths state.ProjectPaths, runID string) func(runlineage.NodeFailure) []string {
	phase, err := project.RunPhaseOf(paths, runID)
	if err != nil {
		return nil
	}
	switch phase {
	case project.RunPhaseRunning:
		target := "rotari resubmit " + runHintLocation(paths) + "--run-id " + executor.ShellQuote(runID)
		return func(node runlineage.NodeFailure) []string {
			if node.ExcludeOption == "" {
				return nil
			}
			return []string{fmt.Sprintf("resubmit: %s --filter-host %s --executor-option=%s", target, executor.ShellQuote(node.Host), executor.ShellQuote(node.ExcludeOption))}
		}
	case project.RunPhaseFinished:
		meta, err := state.LoadMeta(paths.MetaFile)
		if err != nil || meta.LastRunID != runID {
			return nil
		}
		target := "rotari retry " + hintLocation(paths)
		return func(node runlineage.NodeFailure) []string {
			if node.ExcludeOption == "" || node.OwnExecutorOptions {
				return nil
			}
			return []string{fmt.Sprintf("retry: %s --filter-host %s --executor-option=%s --dry-run", target, executor.ShellQuote(node.Host), executor.ShellQuote(node.ExcludeOption))}
		}
	}
	return nil
}
