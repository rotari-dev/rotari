package executor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// TimeoutExitCode is the exit code recorded for a job stopped by its timeout,
// matching GNU timeout.
const TimeoutExitCode = model.TimeoutExitCode

// timeoutGraceSeconds is how long a timed-out job may take to exit after
// SIGTERM, for example to save a checkpoint, before it is killed. Tests
// shorten it.
var timeoutGraceSeconds = 30

// WatchedDirsVariable is the run variable that names, one per line, the
// directories a job's wrapper watches: the files in them that changed while
// the command ran are listed in the attempt's state.WrittenFileName. Relative
// directories are under the job's working directory.
const WatchedDirsVariable = "ROTARI_WATCHED_DIRS"

// OutputSearchesVariable is the wrapper-only run variable that gives a job's
// wrapper the searches, from written.OutputSearches, for the files its
// output declarations can match. The wrapper keeps it and removes it from
// the command's environment.
const OutputSearchesVariable = "ROTARI_OUTPUT_SEARCHES"

// recordWrittenShell defines record_written, which lists the files in the
// watched directories newer than the marker made before the command starts,
// and the files each output search finds newer than it. Every way the
// wrapper ends calls it before the final status, so the lists are complete
// when the coordinator sees the attempt end. Without watched directories or
// searches it makes no marker and does nothing.
func recordWrittenShell() string {
	limit := fmt.Sprint(state.WrittenLimit + 1)
	return `written_dir=${status_path%/*}
written_marker="$written_dir/written.marker"
written_searches=${` + OutputSearchesVariable + `:-}
unset ` + OutputSearchesVariable + `
record_written() {
    [ -n "${` + WatchedDirsVariable + `:-}$written_searches" ] && [ -f "$written_marker" ] || return 0
    if [ -n "${` + WatchedDirsVariable + `:-}" ]; then
        written_tmp="$written_dir/` + state.WrittenFileName + `.tmp.$$"
        printf '%s\n' "$` + WatchedDirsVariable + `" | while IFS= read -r written_root; do
            [ -n "$written_root" ] || continue
            case "$written_root" in /*) ;; *) written_root="$PWD/$written_root" ;; esac
            [ -d "$written_root" ] || continue
            find "$written_root" -type f -newer "$written_marker" -print 2>/dev/null
        done | head -n ` + limit + ` > "$written_tmp" 2>/dev/null
        mv -f "$written_tmp" "$written_dir/` + state.WrittenFileName + `" 2>/dev/null
    fi
    if [ -n "$written_searches" ]; then
        written_tmp="$written_dir/` + state.DeclaredWrittenFileName + `.tmp.$$"
        printf '%s\n' "$written_searches" | while IFS= read -r search_index && IFS= read -r search_base &&
            IFS= read -r search_start && IFS= read -r search_min && IFS= read -r search_max &&
            IFS= read -r search_path && IFS= read -r search_name; do
            case "$search_base" in
                root) search_start="/$search_start" ;;
                job) search_start="$written_dir/$search_start" ;;
                *) search_start="$PWD/$search_start" ;;
            esac
            printf '>%s\n' "$search_index"
            [ -d "$search_start" ] || continue
            (cd "$search_start" 2>/dev/null && find . -mindepth "$search_min" -maxdepth "$search_max" -type f \
                -newer "$written_marker" -path "$search_path" -name "$search_name" -print 2>/dev/null) |
                head -n ` + limit + ` | while IFS= read -r search_found; do
                    printf '%s/%s\n' "$search_start" "${search_found#./}"
                done
        done > "$written_tmp" 2>/dev/null
        mv -f "$written_tmp" "$written_dir/` + state.DeclaredWrittenFileName + `" 2>/dev/null
    fi
    rm -f "$written_marker"
}
`
}

// GPUsVariable is the resolved GPU count exposed to the job command.
const GPUsVariable = "ROTARI_GPU_COUNT"

// AssumedGPUsVariable is the wrapper-only fallback supplied by
// add --assume-gpus when the wrapper cannot detect a count.
const AssumedGPUsVariable = "ROTARI_ASSUMED_GPU_COUNT"

// CPUsVariable is the resolved CPU count exposed to the job command.
const CPUsVariable = "ROTARI_CPU_COUNT"

// AssumedCPUsVariable is the wrapper-only fallback supplied by
// add --assume-cpus when the wrapper cannot detect a count.
const AssumedCPUsVariable = "ROTARI_ASSUMED_CPU_COUNT"

// Sources of the GPU count a wrapper records in status.json, as
// WrapperStatus.GPUsSource.
const (
	GPUsFromAssumption         = "assumed"
	GPUsFromSlurm              = "slurm"
	GPUsFromPBSGPUFile         = "pbs_gpufile"
	GPUsFromCUDAVisibleDevices = "cuda_visible_devices"
)

// Sources of the CPU count a wrapper records in status.json, as
// WrapperStatus.CPUsSource.
const (
	CPUsFromAssumption = "assumed"
	CPUsFromSlurm      = "slurm"
	CPUsFromLSF        = "lsf"
	CPUsFromCondor     = "condor"
)

// detectGPUsShell sets gpus_json to the GPU count of the attempt and where
// it came from, as JSON fields to append to status.json, or to "" when the
// count is unknown. In order: Slurm's SLURM_GPUS_ON_NODE, times
// SLURM_JOB_NUM_NODES, which Slurm unsets when no GPU was allocated;
// Torque's PBS_GPUFILE, one line per GPU on every node, missing when none
// was assigned; CUDA_VISIBLE_DEVICES (OpenPBS's cgroups hook, LSF, a local
// setup), which lists this node's GPUs only, so a job on more than one host
// is unknown; finally add --assume-gpus when no source detected a count.
// HTCondor sets CUDA_VISIBLE_DEVICES to 10000 for a job without GPUs.
// Other values are unknown rather than guessed. The resolved count is
// exposed to the job as ROTARI_GPU_COUNT, empty when unknown. The count is
// multiplied with expr, because a shell arithmetic error would end the
// wrapper before it records the attempt; a count that is not a plain
// decimal of at most six digits is unknown, so status.json stays valid JSON
// that fits an int.
func detectGPUsShell() string {
	return `gpus=
gpus_source=
if [ -n "${SLURM_JOB_ID:-}" ] && [ -n "${SLURM_GPUS_ON_NODE:-}" ]; then
    gpus=$(expr "$SLURM_GPUS_ON_NODE" \* "${SLURM_JOB_NUM_NODES:-1}" 2>/dev/null)
    gpus_source=` + GPUsFromSlurm + `
elif [ -n "${SLURM_JOB_ID:-}" ] && [ -z "${CUDA_VISIBLE_DEVICES:-}" ]; then
    gpus=0
    gpus_source=` + GPUsFromSlurm + `
elif [ -n "${PBS_GPUFILE:-}" ]; then
    gpus=0
    [ -f "$PBS_GPUFILE" ] && gpus=$(grep -c . "$PBS_GPUFILE" 2>/dev/null)
    gpus_source=` + GPUsFromPBSGPUFile + `
elif [ "${CUDA_VISIBLE_DEVICES+set}" = set ]; then
    gpus_hosts=1
    if [ -n "${SLURM_JOB_ID:-}" ]; then
        gpus_hosts=${SLURM_JOB_NUM_NODES:-1}
    elif [ -n "${PBS_NODEFILE:-}" ] && [ -f "$PBS_NODEFILE" ]; then
        gpus_hosts=$(sort -u "$PBS_NODEFILE" | grep -c .)
    elif [ -n "${LSB_HOSTS:-}" ]; then
        gpus_hosts=$(printf '%s\n' "$LSB_HOSTS" | tr -s ' \t' '\n\n' | sort -u | grep -c .)
    fi
    if [ "$gpus_hosts" = 1 ]; then
        case "$CUDA_VISIBLE_DEVICES" in
        "" | NoDevFiles | -1 | 10000) gpus=0 ;;
        *) gpus=$(printf '%s\n' "$CUDA_VISIBLE_DEVICES" | tr ',' '\n' | grep -c .) ;;
        esac
        gpus_source=` + GPUsFromCUDAVisibleDevices + `
    fi
fi
case "$gpus" in
"" | *[!0-9]* | 0?* | ???????*) gpus=; gpus_source= ;;
esac
if [ -z "$gpus_source" ] && [ -n "${` + AssumedGPUsVariable + `:-}" ]; then
    gpus=$` + AssumedGPUsVariable + `
    gpus_source=` + GPUsFromAssumption + `
fi
case "$gpus" in
"" | *[!0-9]* | 0?* | ???????*) gpus_json=; ` + GPUsVariable + `= ;;
*) gpus_json=",\"gpus\":$gpus,\"gpus_source\":\"$gpus_source\""; ` + GPUsVariable + `=$gpus ;;
esac
export ` + GPUsVariable + `
unset ` + AssumedGPUsVariable + `
`
}

// detectCPUsShell records verified scheduler allocation counts or the
// explicit fallback. Slurm's per-node list is summed, while LSF provides the
// total directly and HTCondor in the ad of the job's slot. Other scheduler values are left unknown.
func detectCPUsShell() string {
	return `cpus=
cpus_source=
if [ -n "${SLURM_JOB_ID:-}" ]; then
    cpus=$(printf '%s\n' "${SLURM_JOB_CPUS_PER_NODE:-}" | awk -F, '
        {
            total = 0
            for (i = 1; i <= NF; i++) {
                count = $i
                repeat = 1
                if ($i ~ /^[0-9]+\(x[0-9]+\)$/) {
                    sub(/\(x[0-9]+\)$/, "", count)
                    repeat = $i
                    sub(/^[0-9]+\(x/, "", repeat)
                    sub(/\)$/, "", repeat)
                } else if ($i !~ /^[0-9]+$/) {
                    bad = 1
                    break
                }
                if (count !~ /^[0-9]+$/ || repeat !~ /^[0-9]+$/ || count < 1 || repeat < 1) {
                    bad = 1
                    break
                }
                total += count * repeat
                if (total > 100000) {
                    bad = 1
                    break
                }
            }
            if (!bad && total > 0) printf "%.0f", total
        }')
    [ -n "$cpus" ] && cpus_source=` + CPUsFromSlurm + `
elif [ -n "${LSB_DJOB_NUMPROC:-}" ]; then
    cpus=$(printf '%s\n' "$LSB_DJOB_NUMPROC" | awk '/^[0-9]+$/ && $0 >= 1 && $0 <= 100000 { printf "%.0f", $0 }')
    [ -n "$cpus" ] && cpus_source=` + CPUsFromLSF + `
elif [ -n "${_CONDOR_MACHINE_AD:-}" ] && [ -r "$_CONDOR_MACHINE_AD" ]; then
    cpus=$(awk '$1 == "Cpus" && $2 == "=" && $3 ~ /^[0-9]+$/ && $3 >= 1 && $3 <= 100000 { printf "%.0f", $3; exit }' "$_CONDOR_MACHINE_AD")
    [ -n "$cpus" ] && cpus_source=` + CPUsFromCondor + `
fi
if [ -z "$cpus_source" ] && [ -n "${` + AssumedCPUsVariable + `:-}" ]; then
    cpus=$(printf '%s\n' "$` + AssumedCPUsVariable + `" | awk '/^[0-9]+$/ && $0 >= 1 && $0 <= 100000 { printf "%.0f", $0 }')
    [ -n "$cpus" ] && cpus_source=` + CPUsFromAssumption + `
fi
case "$cpus" in
"" | *[!0-9]* | 0* | ???????*) cpus_json=; ` + CPUsVariable + `= ;;
*) cpus_json=",\"cpus\":$cpus,\"cpus_source\":\"$cpus_source\""; ` + CPUsVariable + `=$cpus ;;
esac
export ` + CPUsVariable + `
unset ` + AssumedCPUsVariable + `
`
}

// inheritedAllocationVariables are the scheduler variables the wrapper's
// detection reads, which a local job inherits from an enclosing allocation.
var inheritedAllocationVariables = []string{
	"SLURM_JOB_ID", "SLURM_GPUS_ON_NODE", "SLURM_JOB_NUM_NODES", "SLURM_JOB_CPUS_PER_NODE",
	"PBS_GPUFILE", "PBS_NODEFILE", "LSB_HOSTS", "LSB_DJOB_NUMPROC",
	"_CONDOR_MACHINE_AD",
}

// allocationIDVariables identify an enclosing Slurm, PBS, LSF, or HTCondor
// allocation; SGE's JOB_ID counts only with SGE_ROOT.
var allocationIDVariables = []string{"SLURM_JOB_ID", "PBS_JOBID", "PBS_GPUFILE", "LSB_JOBID", "_CONDOR_JOB_AD"}

// localDetectionShell is the detection of a job the local executor runs on
// this host, whose wrapper exports environment. A local job started inside
// a scheduler allocation inherits the allocation's variables, which
// describe the whole allocation, not the job: with several local jobs at
// once, each would claim all of it. So the scheduler variables the job's
// own environment does not set are hidden from detection, as is an
// inherited CUDA_VISIBLE_DEVICES inside an allocation, and restored before
// the command starts; the job sees them as before. What remains is a count
// the job's environment gives, CUDA_VISIBLE_DEVICES outside an allocation,
// or the --assume-gpus and --assume-cpus fallbacks.
func localDetectionShell(environment []string) string {
	own := make(map[string]bool, len(environment))
	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		own[name] = true
	}
	var hidden, ids []string
	for _, name := range inheritedAllocationVariables {
		if !own[name] {
			hidden = append(hidden, name)
		}
	}
	for _, name := range allocationIDVariables {
		if !own[name] {
			ids = append(ids, "${"+name+":-}")
		}
	}
	if !own["JOB_ID"] {
		ids = append(ids, "${SGE_ROOT:+${JOB_ID:-}}")
	}
	script := `rotari_hidden=
rotari_hide() {
    eval "rotari_set=\${$1+set}"
    if [ -n "$rotari_set" ]; then
        eval "rotari_saved_$1=\$$1"
        rotari_hidden="$rotari_hidden $1"
        unset "$1"
    fi
}
`
	if !own["CUDA_VISIBLE_DEVICES"] && len(ids) > 0 {
		script += `[ -n "` + strings.Join(ids, "") + `" ] && rotari_hide CUDA_VISIBLE_DEVICES
`
	}
	for _, name := range hidden {
		script += "rotari_hide " + name + "\n"
	}
	return script + detectGPUsShell() + detectCPUsShell() + `for rotari_name in $rotari_hidden; do
    eval "$rotari_name=\$rotari_saved_$rotari_name; export $rotari_name; unset rotari_saved_$rotari_name"
done
unset rotari_hidden rotari_set rotari_name
`
}

// TimeoutMessage describes a job stopped by a timeout of seconds.
func TimeoutMessage(seconds int) string {
	return fmt.Sprintf("timed out after %s", time.Duration(seconds)*time.Second)
}

// StatusWrapperScript runs a job's command and records its progress in
// status.json. A positive timeout (a model.ParseTimeout duration) stops the
// command that long after it starts. It detects the job's GPU and CPU
// counts from the scheduler allocation it runs in.
func StatusWrapperScript(command []string, jobDir string, environment []string, workingDirectory string, checks Prestart, timeout string, envMode ...string) string {
	return statusWrapperScript(shellCommandLine(command), jobDir, environment, workingDirectory, checks, timeout, schedulerDetectionShell(), envMode...)
}

// LocalStatusWrapperScript is StatusWrapperScript for a job the local
// executor runs: it does not read an enclosing scheduler allocation's
// variables as the job's counts (localDetectionShell).
func LocalStatusWrapperScript(command []string, jobDir string, environment []string, workingDirectory string, checks Prestart, timeout string, envMode ...string) string {
	return statusWrapperScript(shellCommandLine(command), jobDir, environment, workingDirectory, checks, timeout, localDetectionShell(environment), envMode...)
}

// LocalStatusWrapperScriptWithLogForwarder is
// StatusWrapperScriptWithLogForwarder with the local executor's detection.
func LocalStatusWrapperScriptWithLogForwarder(command []string, jobDir string, environment []string, workingDirectory string, checks Prestart, timeout, openMode string, outputPaths, errorPaths []string, helper string, envMode ...string) string {
	return statusWrapperScript(forwardedCommandLine(command, openMode, outputPaths, errorPaths, helper), jobDir, environment, workingDirectory, checks, timeout, localDetectionShell(environment), envMode...)
}

// schedulerDetectionShell detects an attempt's GPU and CPU counts from its
// scheduler allocation.
func schedulerDetectionShell() string {
	return detectGPUsShell() + detectCPUsShell()
}

func statusWrapperScript(commandLine, jobDir string, environment []string, workingDirectory string, checks Prestart, timeout, detection string, envMode ...string) string {
	statusPath := filepath.Join(jobDir, "status.json")
	exports := make([]string, 0, len(environment))
	for _, entry := range environment {
		parts := strings.SplitN(entry, "=", 2)
		if len(parts) == 2 {
			exports = append(exports, "export "+parts[0]+"="+ShellQuote(parts[1]))
		}
	}
	seconds := model.TimeoutSeconds(timeout)
	if len(envMode) > 0 && envMode[0] == model.EnvModeNone {
		cleanEnvironment := []string{"PATH=/usr/local/bin:/usr/bin:/bin"}
		for _, entry := range environment {
			name, _, _ := strings.Cut(entry, "=")
			if name == GPUsVariable || name == AssumedGPUsVariable || name == CPUsVariable || name == AssumedCPUsVariable || name == OutputSearchesVariable {
				continue
			}
			cleanEnvironment = append(cleanEnvironment, entry)
		}
		assignments := make([]string, 0, len(cleanEnvironment))
		for _, entry := range cleanEnvironment {
			assignments = append(assignments, ShellQuote(entry))
		}
		commandLine = "env -i " + strings.Join(assignments, " ") + " " + GPUsVariable + "=\"$gpus\" " + CPUsVariable + "=\"$cpus\" " + commandLine
	}
	return "#!/bin/sh\nset +e\n" + processGroupLeaderShell(seconds) + "status_path=" + ShellQuote(statusPath) + "\n" + strings.Join(exports, "\n") + "\n" +
		statusWrapperBody(commandLine, seconds, detection, prestartShell(workingDirectory, checks))
}

// Prestart is what a job's wrapper checks on the node before the command
// starts, after changing to its working directory: each RequireReadable
// path, and Probe, the shell command line of rotari probe with the job's
// add --require-gpus and --require-free requirements, empty without any
// (see JobPrestart).
type Prestart struct {
	RequireReadable []string
	Probe           string
	// ProbeRotari is the rotari binary Probe runs, named when it cannot.
	ProbeRotari string
	// ProbeAllocatedGPUs says to pass Probe the GPUs the wrapper detected as
	// allocated (--allocated-gpus), for a job requiring GPUs.
	ProbeAllocatedGPUs bool
}

// probeExecutable locates the rotari binary a job's wrapper runs rotari
// probe with: the coordinator's own, so the binary that checks is the one
// that planned the run. Tests replace it.
var probeExecutable = os.Executable

// JobPrestart returns job's prestart checks. Its probe runs the
// coordinator's rotari binary by its path, never one found on PATH, with
// the job's environment as envMode gives it to the command (wrapEnvironment);
// a wrapper that already runs in that environment passes an empty envMode.
func JobPrestart(job model.JobSpec, envMode string) (Prestart, error) {
	checks := Prestart{RequireReadable: job.RequireReadable}
	if job.RequireGPUs == nil && len(job.RequireFree) == 0 {
		return checks, nil
	}
	rotari, err := probeExecutable()
	if err != nil {
		return Prestart{}, fmt.Errorf("locate the rotari binary to check the job's requirements: %w", err)
	}
	words := []string{rotari, "probe"}
	if job.RequireGPUs != nil {
		words = append(words, "--require-gpus", strconv.Itoa(*job.RequireGPUs))
	}
	for _, entry := range job.RequireFree {
		words = append(words, "--require-free", entry)
	}
	checks.Probe = wrapEnvironment(jobEnvironment(job), envMode, shellCommandLine(words))
	checks.ProbeRotari = rotari
	checks.ProbeAllocatedGPUs = job.RequireGPUs != nil
	return checks, nil
}

// prestartShell changes to a job's working directory, checks that each of
// its required readable paths is readable, and a directory also searchable,
// on the node, and runs its probe, before the command starts. The paths are
// literal and relative ones are under the working directory. A failed step
// calls the wrapper's prestart_failed with the prefixes of the stderr line
// and of the error (model.*LogPrefix and model.*ErrorPrefix), the path or
// requirement, and the same as JSON string content for status.json.
//
// The probe's report goes to the attempt (rotari probe saves it there) and
// its stderr to the job's stderr. Any other exit than 0 fails the job, so the
// command never runs unchecked: the error is the first requirement the
// probe found not met, or else that rotari could not be run or could not
// check them.
func prestartShell(workingDirectory string, checks Prestart) string {
	var script strings.Builder
	failed := func(logPrefix, errorPrefix, path string) string {
		return "prestart_failed " + ShellQuote(logPrefix) + " " + ShellQuote(errorPrefix) + " " + ShellQuote(path) + " " + ShellQuote(jsonStringContent(path)) + "\n"
	}
	if workingDirectory != "" {
		script.WriteString("cd " + ShellQuote(workingDirectory) + " || " + failed(model.InaccessibleWorkdirLogPrefix, model.InaccessibleWorkdirErrorPrefix, workingDirectory))
	}
	script.WriteString("export PWD=\"$PWD\"\n") // NOSONAR: PWD is the effective job directory, not a credential.
	for _, path := range checks.RequireReadable {
		quoted := ShellQuote(path)
		script.WriteString("[ -r " + quoted + " ] && { [ ! -d " + quoted + " ] || [ -x " + quoted + " ]; } || " + failed(model.UnreadablePathLogPrefix, model.UnreadablePathErrorPrefix, path))
	}
	if checks.Probe != "" {
		probe := checks.Probe
		if checks.ProbeAllocatedGPUs {
			// The GPUs the scheduler allocated, as detectGPUsShell found them
			// in the wrapper's full environment, which --env-mode NONE hides
			// from the probe; not a count --assume-gpus supplied. A count for
			// all of a job's nodes is at least this node's, so it can only
			// miss a shortfall of the allocation, never invent one.
			script.WriteString(`probe_allocated=
case ${gpus_source:-} in
` + GPUsFromSlurm + "|" + GPUsFromPBSGPUFile + "|" + GPUsFromCUDAVisibleDevices + `)
    case ${gpus:-} in "" | *[!0-9]*) ;; *) probe_allocated=--allocated-gpus=$gpus ;; esac ;;
esac
`)
			probe += " $probe_allocated"
		}
		script.WriteString(`probe_status=0
probe_errors=$( { ` + probe + ` >/dev/null; } 2>&1 ) || probe_status=$?
[ -z "$probe_errors" ] || printf '%s\n' "$probe_errors" >&2
if [ "$probe_status" -ne 0 ]; then
    case $probe_status in
    126|127) probe_detail=` + ShellQuote("cannot run "+checks.ProbeRotari+" to check the requirements") + ` ;;
    *) probe_detail=$(printf '%s\n' "$probe_errors" | sed -n ` + ShellQuote("s/^"+model.ProbeRequirementNotMetPrefix+" //p") + ` | head -n 1)
       [ -n "$probe_detail" ] || probe_detail="rotari probe could not check the requirements (exit $probe_status)" ;;
    esac
    probe_detail_json=$(printf '%s' "$probe_detail" | tr -d '\000-\037' | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g')
    prestart_failed ` + ShellQuote(model.UnmetRequirementLogPrefix) + " " + ShellQuote(model.UnmetRequirementErrorPrefix) + ` "$probe_detail" "$probe_detail_json"
fi
`)
	}
	return script.String()
}

// prestartFailureLog writes the stderr line of a failed prestartShell step
// from prestart_failed's arguments and the shell expression host.
func prestartFailureLog(host string) string {
	return `printf '%s%s: %s\n' "$1" ` + host + ` "$3" >&2
`
}

// jsonStringContent is value encoded as a JSON string, without the quotes.
func jsonStringContent(value string) string {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	encoded := strings.TrimSuffix(buffer.String(), "\n")
	return encoded[1 : len(encoded)-1]
}

func StatusWrapperScriptWithDestinations(command []string, jobDir string, environment []string, workingDirectory string, checks Prestart, timeout, logMode, openMode string, outputPaths, errorPaths []string, envMode ...string) string {
	return StatusWrapperScriptWithLogForwarder(command, jobDir, environment, workingDirectory, checks, timeout, openMode, outputPaths, errorPaths, "rotari", envMode...)
}

// condorWrapperScript is the wrapper of an HTCondor job. HTCondor may start
// a job again after evicting it, although the job's requirements forbid
// that, so the wrapper first claims the attempt's only start: a second one
// records a failure, unless the first already finished, and does not run the
// command.
func condorWrapperScript(job model.JobSpec, jobDir string, checks Prestart) string {
	claim := `if ! mkdir "${status_path}.started" 2>/dev/null && [ -d "${status_path}.started" ]; then
    echo "rotari: ` + condorSecondStart + `" >&2
    grep -q '"phase":"finished"' "$status_path" 2>/dev/null || write_status finished 1 "` + condorSecondStart + `"
    exit 1
fi
`
	commandLine := forwardedCommandLine(job.Command, job.OpenMode, job.Output, job.Error, "rotari")
	return statusWrapperScript(commandLine, jobDir, jobEnvironment(job), job.WorkingDirectory, checks, job.Timeout, claim+schedulerDetectionShell(), job.EnvMode)
}

const condorSecondStart = "HTCondor started the job again after its first start; the command did not run twice"

func StatusWrapperScriptWithLogForwarder(command []string, jobDir string, environment []string, workingDirectory string, checks Prestart, timeout, openMode string, outputPaths, errorPaths []string, helper string, envMode ...string) string {
	return statusWrapperScript(forwardedCommandLine(command, openMode, outputPaths, errorPaths, helper), jobDir, environment, workingDirectory, checks, timeout, schedulerDetectionShell(), envMode...)
}

// forwardedCommandLine runs command, through helper's log forwarder when
// it has output or error destinations.
func forwardedCommandLine(command []string, openMode string, outputPaths, errorPaths []string, helper string) string {
	if len(outputPaths) == 0 && len(errorPaths) == 0 {
		return shellCommandLine(command)
	}
	if openMode == "" {
		openMode = model.OpenModeAppend
	}
	return logForwardCommandLine(helper, openMode, outputPaths, errorPaths, command)
}

func logForwardCommandLine(helper, openMode string, outputPaths, errorPaths, command []string) string {
	if openMode == "" {
		openMode = model.OpenModeAppend
	}
	parts := []string{ShellQuote(helper), "__log-forward", "--open-mode", ShellQuote(openMode)}
	for _, path := range outputPaths {
		parts = append(parts, "--output", ShellQuote(path))
	}
	for _, path := range errorPaths {
		parts = append(parts, "--error", ShellQuote(path))
	}
	parts = append(parts, "--", shellCommandLine(command))
	return strings.Join(parts, " ")
}

// processGroupLeaderShell makes a wrapper with a timeout the leader of its
// own process group, so the watchdog's "kill 0" reaches only the wrapper and
// the job. The local executor already starts wrappers that way, and
// schedulers normally do; otherwise the wrapper re-executes itself under
// setsid, which keeps its PID. It sets group_leader when that holds. The
// process group is read from /proc, because some ps implementations, such as
// BusyBox's, do not accept -p; ps is the fallback without /proc.
func processGroupLeaderShell(timeoutSeconds int) string {
	if timeoutSeconds <= 0 {
		return ""
	}
	return `wrapper_pgid() {
    pgid=
    [ -r /proc/$$/stat ] && pgid=$(sed 's/.*) //' /proc/$$/stat 2>/dev/null | awk '{print $3}')
    [ -n "$pgid" ] || pgid=$(ps -o pgid= -p $$ 2>/dev/null | tr -d ' ')
    echo "$pgid"
}
if [ "$(wrapper_pgid)" != "$$" ] && [ -z "${ROTARI_WRAPPER_SETSID:-}" ] && [ -f "$0" ] && command -v setsid >/dev/null 2>&1; then
    ROTARI_WRAPPER_SETSID=1 exec setsid /bin/sh "$0" "$@"
fi
unset ROTARI_WRAPPER_SETSID
group_leader=
[ "$(wrapper_pgid)" = "$$" ] && group_leader=1
`
}

func shellCommandLine(command []string) string {
	quoted := make([]string, 0, len(command))
	for _, arg := range command {
		quoted = append(quoted, ShellQuote(arg))
	}
	return strings.Join(quoted, " ")
}

// statusWrapperBody records status around commandLine for the local and
// scheduler wrappers, with the GPU and CPU counts detection finds; the
// caller sets status_path. Signals mark the job cancelled unless the timeout
// watchdog stopped it, which records a failure with TimeoutExitCode. Once
// the running status, with the host and start time, is recorded and signals
// and the timeout are handled, prestart (see prestartShell) changes to the
// working directory and checks the required readable paths; a failed step
// records a failure with exit code 1 and its error, and the command does not
// start.
func statusWrapperBody(commandLine string, timeoutSeconds int, detection, prestart string) string {
	message := TimeoutMessage(timeoutSeconds)
	watchdog := ""
	if timeoutSeconds > 0 {
		// Signalling the process group is only safe when the wrapper leads
		// it; otherwise the timeout is reported as not enforced.
		watchdog = "if [ -z \"$group_leader\" ]; then\n    echo \"rotari: timeout not enforced: the job wrapper could not get its own process group\" >&2\nelse\n" + watchdogShell(timeoutSeconds,
			": > \"$timed_out_marker\"\n    trap '' TERM\n    kill -TERM 0\n    trap '[ \"${!:-}\" = \"$timer_previous\" ] || kill \"$!\" 2>/dev/null; exit 0' TERM",
			"if kill -0 $$ 2>/dev/null; then\n        record_written\n        write_status finished "+fmt.Sprint(TimeoutExitCode)+" \""+message+"\"\n        kill -KILL 0\n    fi") + "fi\n"
	}
	return `case $status_path in /*) ;; *) status_path=$PWD/$status_path ;; esac
hostname=$(hostname 2>/dev/null || true)
# The hostname as JSON string content: control characters dropped, and
# backslashes and quotes escaped.
hostname_json=$(printf '%s' "$hostname" | tr -d '\000-\037' | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g')
# Under Slurm, the node's name as Slurm knows it, which --exclude takes and
# the hostname may not be (a fully qualified name), escaped the same way.
slurm_node_json=
if [ -n "${SLURMD_NODENAME:-}" ]; then
    slurm_node_json=',"slurm_node":"'$(printf '%s' "$SLURMD_NODENAME" | tr -d '\000-\037' | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g')'"'
fi
` + nodeLoadShell("/proc") + `node_start_json=
finish_logs() { :; }
write_status() {
    phase=$1
    code=$2
    error=${3:-}
    tmp="${status_path}.tmp.$$"
    now=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    node_load
    # The finished record keeps the start, so each attempt's start time
    # outlives its running record.
    if [ "$phase" = "running" ]; then
	started_at=$now
	[ -z "$node_json" ] || node_start_json=",\"node_at_start\":$node_json"
	node_json=
	printf '{"phase":"running","hosts":["%s"]%s,"started_at":"%s"%s%s%s%s}\n' "$hostname_json" "$slurm_node_json" "$now" "$gpus_json" "$cpus_json" "$node_start_json" "$node_json" > "$tmp"
    elif [ -n "$error" ]; then
	[ -z "$node_json" ] || node_json=",\"node_at_finish\":$node_json"
	printf '{"phase":"%s","hosts":["%s"]%s,"exit_code":%s,"error":"%s","started_at":"%s","finished_at":"%s"%s%s%s%s}\n' "$phase" "$hostname_json" "$slurm_node_json" "$code" "$error" "${started_at:-}" "$now" "$gpus_json" "$cpus_json" "$node_start_json" "$node_json" > "$tmp"
    else
	[ -z "$node_json" ] || node_json=",\"node_at_finish\":$node_json"
	printf '{"phase":"%s","hosts":["%s"]%s,"exit_code":%s,"started_at":"%s","finished_at":"%s"%s%s%s%s}\n' "$phase" "$hostname_json" "$slurm_node_json" "$code" "${started_at:-}" "$now" "$gpus_json" "$cpus_json" "$node_start_json" "$node_json" > "$tmp"
    fi
    mv -f "$tmp" "$status_path"
}
` + detection + `write_status running 0
` + recordWrittenShell() + `timed_out_marker="${status_path}.timed_out"
cancelled_marker="${status_path%/*}/cancelled"
stopping_marker="${status_path}.stopping"
on_signal() {
	signal=$1
    if [ -f "$timed_out_marker" ]; then
        echo "rotari: job ` + message + `" >&2
		return 0
    fi
    # A cancel may signal the wrapper more than once; handle it once.
    if [ -n "${cancelling:-}" ]; then
        return 0
    fi
    cancelling=1
    # Tell a command still being started to stop before it signals it; see
    # the job start below.
    : > "$stopping_marker" 2>/dev/null || true
    # Traps run between commands, so a signal that arrived while the job was
    # being forked runs this before job_pid is set; $! already names it.
    if [ -z "${job_pid:-}" ] && [ -n "${job_forking:-}" ] && [ "${!:-}" != "$job_previous_pid" ]; then
        job_pid=$!
    fi
    if [ -n "${job_pid:-}" ] && kill -0 "$job_pid" 2>/dev/null; then
        kill -TERM "$job_pid" 2>/dev/null || true
        cancel_timer_stopped=
        trap 'cancel_timer_stopped=1' USR2
        # Record the cancel only once the command has exited, so a command
        # that cleans up on SIGTERM is not reported stopped while it runs.
        # After the grace period, record it and kill what is left.
        # The wrapper stops it with USR1; further cancel signals do not.
        # Its sleep inherits the ignored TERM, so the trap stops it with KILL,
        # naming it by $!, which names it as soon as it is forked; $! still
        # names an earlier process until then.
        (
            trap '' TERM INT QUIT
            timer_previous=${!:-}
            trap '[ "${!:-}" = "$timer_previous" ] || kill -KILL "$!" 2>/dev/null; kill -USR2 "$$" 2>/dev/null; exit 0' USR1
            # The command may have exited and the wrapper may have sent USR1
            # before this trap was installed.
            if ! kill -0 "$job_pid" 2>/dev/null; then
                kill -USR2 "$$" 2>/dev/null
                exit 0
            fi
            sleep ` + fmt.Sprint(timeoutGraceSeconds) + ` &
            wait "$!"
            record_written
            write_status cancelled "$signal"
            if [ -n "$group_leader" ]; then
                kill -KILL 0
            else
                kill -KILL "$job_pid" 2>/dev/null
            fi
        ) </dev/null >/dev/null 2>&1 &
        cancel_killer=$!
        while kill -0 "$job_pid" 2>/dev/null; do
            wait "$job_pid" 2>/dev/null
        done
        # A signal sent while the timer is starting can be lost; retry until
        # it acknowledges the stop or has already exited.
        while [ -z "$cancel_timer_stopped" ] && kill -0 "$cancel_killer" 2>/dev/null; do
            kill -USR1 "$cancel_killer" 2>/dev/null || break
            sleep 0.01
        done
        wait "$cancel_killer" 2>/dev/null
        trap - USR2
    fi
	finish_logs || true
	record_written
	write_status cancelled "$signal"
    exit "$signal"
}
trap 'on_signal 143' TERM
trap 'on_signal 130' INT
trap 'on_signal 131' QUIT
watchdog_pid=
` + watchdog + `
if [ -f "$cancelled_marker" ]; then
    on_signal 143
fi
prestart_failed() {
    ` + prestartFailureLog(`"$hostname"`) + `    [ -z "$watchdog_pid" ] || kill "$watchdog_pid" 2>/dev/null
    finish_logs || true
    write_status finished 1 "$2$hostname_json: $4"
    exit 1
}
` + prestart + `if [ -n "${` + WatchedDirsVariable + `:-}$written_searches" ]; then
    # A file stamped in the same clock tick as the marker is not newer than
    # it, so the command starts only once a file made now is strictly newer:
    # one tick of the filesystem's timestamps, or a second where they keep
    # whole seconds, bounded at about two seconds.
    if : > "$written_marker" 2>/dev/null; then
        written_probe="$written_marker.probe"
        written_tries=0
        while [ "$written_tries" -lt 200 ]; do
            : > "$written_probe" 2>/dev/null || break
            [ -n "$(find "$written_probe" -newer "$written_marker" 2>/dev/null)" ] && break
            written_tries=$((written_tries + 1))
            sleep 0.01
        done
        rm -f "$written_probe"
    fi
fi
job_pid=
job_previous_pid=${!:-}
job_forking=1
# Until it execs the command, the forked job runs this shell's TERM trap,
# which would swallow a cancel signal. It resets TERM first and does not
# start the command if a cancel has begun meanwhile.
( trap - TERM; [ -f "$stopping_marker" ] && exit 143; exec ` + commandLine + ` ) &
job_pid=$!
if [ -f "$cancelled_marker" ]; then
    on_signal 143
fi
wait "$job_pid"
code=$?
if [ -f "$timed_out_marker" ]; then
	while kill -0 "$job_pid" 2>/dev/null; do
		wait "$job_pid"
		code=$?
	done
	code=` + fmt.Sprint(TimeoutExitCode) + `
	[ -z "$watchdog_pid" ] || kill "$watchdog_pid" 2>/dev/null
	record_written
	write_status finished "$code" "` + message + `"
else
	[ -z "$watchdog_pid" ] || kill "$watchdog_pid" 2>/dev/null
	finish_logs || code=1
	record_written
	write_status finished "$code"
fi
exit "$code"
`
}

// nodeLoadShell defines node_load, which sets node_json to the node's
// model.NodeLoad as a JSON object, read from the files of proc, or to nothing
// when none can be read. One awk reads them all, and only values of the
// expected form are written, so status.json stays valid whatever they hold.
func nodeLoadShell(proc string) string {
	return `node_load() {
    node_json=
    set --
    for node_file in loadavg stat meminfo; do
        node_file=` + ShellQuote(proc) + `/$node_file
        [ ! -r "$node_file" ] || set -- "$@" "$node_file"
    done
    [ "$#" -gt 0 ] || return 0
    node_json=$(awk '
        FILENAME ~ /loadavg$/ && $1 ~ /^[0-9]+[.][0-9]+$/ && $2 ~ /^[0-9]+[.][0-9]+$/ && $3 ~ /^[0-9]+[.][0-9]+$/ {
            load = "\"load\":{\"one\":" $1 ",\"five\":" $2 ",\"fifteen\":" $3 "}"
        }
        FILENAME ~ /stat$/ && /^cpu[0-9]/ { cpus++ }
        FILENAME ~ /meminfo$/ && $2 ~ /^[0-9]+$/ && $3 == "kB" {
            if ($1 == "MemTotal:") total = $2
            if ($1 == "MemAvailable:") available = $2
        }
        END {
            out = load
            if (cpus) out = out (out == "" ? "" : ",") "\"cpus\":" cpus
            if (total != "" && available != "")
                out = out (out == "" ? "" : ",") sprintf("\"memory_available_bytes\":%.0f,\"memory_total_bytes\":%.0f", available * 1024, total * 1024)
            if (out != "") print "{" out "}"
        }' "$@" </dev/null 2>/dev/null) || node_json=
}
`
}

// watchdogShell starts a background watchdog that sleeps seconds, runs
// onTimeout, waits timeoutGraceSeconds for the job to exit, then runs
// escalate. Terminating the watchdog, as the wrapper does when the command
// finishes first, stops it at either sleep. It sets watchdog_pid.
func watchdogShell(seconds int, onTimeout, escalate string) string {
	// The trap names the running sleep by $!, which changes as soon as a
	// sleep is forked, so a TERM between a fork and the next command still
	// stops it.
	return fmt.Sprintf(`(
    timer_previous=${!:-}
    trap '[ "${!:-}" = "$timer_previous" ] || kill "$!" 2>/dev/null; exit 0' TERM
    sleep %d &
    wait "$!"
    %s
    timer_previous=${!:-}
    sleep %d &
    wait "$!"
    %s
) </dev/null >/dev/null 2>&1 &
watchdog_pid=$!
`, seconds, onTimeout, timeoutGraceSeconds, escalate)
}

func ShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
