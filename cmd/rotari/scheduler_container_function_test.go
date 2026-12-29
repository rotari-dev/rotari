package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
)

// containerPython is the Python, with the rotari client installed, that
// scripts/scheduler-integration.sh puts in the state directory.
const containerPython = "/state/python/bin/python3"

// schedulerJobIDVariables name the variable each scheduler sets in its jobs.
var schedulerJobIDVariables = map[string]string{
	"slurm": "SLURM_JOB_ID",
	"pbs":   "PBS_JOBID",
	"sge":   "JOB_ID",
	"lsf":   "LSB_JOBID",
	// HTCondor gives a job its slot, not its ID, in a variable.
	"condor": "_CONDOR_SLOT",
}

const functionJobModule = `import os
import pathlib
import time


def job_id(variable):
    return os.environ.get(variable)


def fail(value):
    raise ValueError(f"bad {value}")


def meet(directory, item):
    """Return only once the other item's call is running too."""
    pathlib.Path(directory, f"met-{item}").touch()
    deadline = time.monotonic() + 60
    while not pathlib.Path(directory, f"met-{1 - item}").exists():
        if time.monotonic() > deadline:
            raise TimeoutError(f"item {item} ran alone")
        time.sleep(0.1)
    return item * 10
`

const functionJobDriver = `import functools
import sys

import jobcode
from rotari import Rotari

binary, basedir, executor, variable = sys.argv[1:]
project = Rotari(binary, basedir=basedir, project="p")
value = project.add_function(jobcode.job_id, (variable,), executor=executor)
failing = project.add_function(jobcode.fail, (1,), executor=executor)
mapped = project.map_function(
    functools.partial(jobcode.meet, basedir),
    range(2),
    num_jobs=1,
    num_workers=2,
    executor=executor,
)
project.run(async_=True)

native_id = value.result(timeout=180)
assert native_id, f"{variable} is not set in the job"
error = failing.exception(timeout=180)
assert isinstance(error, ValueError), repr(error)
assert str(error) == "bad 1", repr(error)
values = mapped.results(timeout=180)
assert values == [0, 10], repr(values)
print("function jobs passed")
`

func TestSchedulerContainerRunsPythonFunctions(t *testing.T) {
	project := newContainerProject(t)
	variable := schedulerJobIDVariables[project.config.executor]
	if variable == "" {
		t.Fatalf("no job ID variable for executor %q", project.config.executor)
	}
	if output, code := project.shell(30*time.Second, containerPython+" -c 'import rotari'"); code != 0 {
		t.Fatalf("no usable Python at %s; see what scripts/scheduler-integration.sh said about it\n%s", containerPython, output)
	}
	for name, content := range map[string]string{"jobcode.py": functionJobModule, "driver.py": functionJobDriver} {
		script := fmt.Sprintf("printf %%s %s > %s", executor.ShellQuote(content), executor.ShellQuote(project.file(name)))
		if output, code := project.shell(30*time.Second, script); code != 0 {
			t.Fatalf("write %s exit = %d\n%s", name, code, output)
		}
	}
	command := fmt.Sprintf("ROTARI_MASTERDIR=%s %s %s %s %s %s %s",
		executor.ShellQuote(project.baseDir+"/master"), containerPython, executor.ShellQuote(project.file("driver.py")),
		executor.ShellQuote(project.rotari), executor.ShellQuote(project.baseDir), project.config.executor, variable)
	output, code := project.shellWithReport(command)
	if code != 0 {
		t.Fatalf("driver exit = %d\n%s", code, output)
	}
	t.Log(output)
}
