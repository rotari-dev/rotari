package run

import (
	"fmt"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
)

type EnvironmentNames struct {
	BaseDir, ProjectName, RunID, JobID, Executor, Bin, RunDir, JobDir, CWD string
	JobName, ArrayTaskID, ArrayFirst, ArrayLast, ArraySize                 string
	RunName, LocalConcurrency, BatchConcurrency, Retry, ExecutorOptions    string
	// WatchedDirs is the variable the job wrapper reads its watched
	// directories from, one per line.
	WatchedDirs string
	// OutputSearches is the wrapper-only variable that gives the job's
	// wrapper the searches for its output declarations.
	OutputSearches string
	// GPUs is the resolved count exposed to the job by its wrapper. The run
	// sets it empty before detection so inherited and user values do not pass
	// through when the count is unknown.
	GPUs string
	// AssumedGPUs is a wrapper-only fallback set by add --assume-gpus.
	AssumedGPUs string
	// CPUs is the resolved count exposed to the job by its wrapper.
	CPUs string
	// AssumedCPUs is a wrapper-only fallback set by add --assume-cpus.
	AssumedCPUs string
}

type EnvironmentConfig struct {
	Names             EnvironmentNames
	BaseDir           string
	ProjectName       string
	RunID             string
	RunDir            string
	RunName           string
	Bin               string
	CWD               string
	LocalConcurrency  int
	BatchConcurrency  int
	Retry             int
	ExecutorOptions   []string
	WatchDirs         []string
	Inherited         map[string]string
	CallerEnvironment map[string]string
	Defaults          []string
	JobDir            func(runDir string, job model.JobSpec) (string, error)
}

func PrepareJobEnvironments(jobs []model.JobSpec, config EnvironmentConfig) {
	for index := range jobs {
		job := &jobs[index]
		jobDir, err := config.JobDir(config.RunDir, *job)
		if err != nil {
			continue
		}
		workingDirectory := job.WorkingDirectory
		if workingDirectory == "" {
			workingDirectory = config.CWD
		}
		environment := []string{
			config.Names.BaseDir + "=" + config.BaseDir,
			config.Names.ProjectName + "=" + config.ProjectName,
			config.Names.RunID + "=" + config.RunID,
			config.Names.JobID + "=" + job.ID,
			config.Names.Executor + "=" + job.Executor,
			config.Names.Bin + "=" + config.Bin,
			config.Names.RunDir + "=" + config.RunDir,
			config.Names.JobDir + "=" + jobDir,
			config.Names.CWD + "=" + config.CWD,
			"PWD=" + workingDirectory,
		}
		if job.Name != "" {
			environment = append(environment, config.Names.JobName+"="+job.Name)
		}
		if job.ArrayTaskID != nil {
			environment = append(environment,
				fmt.Sprintf("%s=%d", config.Names.ArrayTaskID, *job.ArrayTaskID),
				fmt.Sprintf("%s=%d", config.Names.ArrayFirst, job.ArrayFirst),
				fmt.Sprintf("%s=%d", config.Names.ArrayLast, job.ArrayLast),
				fmt.Sprintf("%s=%d", config.Names.ArraySize, job.ArraySize),
			)
		}
		if config.RunName != "" {
			environment = append(environment, config.Names.RunName+"="+config.RunName)
		}
		environment = append(environment,
			fmt.Sprintf("%s=%d", config.Names.LocalConcurrency, config.LocalConcurrency),
			fmt.Sprintf("%s=%d", config.Names.BatchConcurrency, config.BatchConcurrency),
			fmt.Sprintf("%s=%d", config.Names.Retry, config.Retry),
		)
		if len(config.ExecutorOptions) > 0 {
			environment = append(environment, config.Names.ExecutorOptions+"="+strings.Join(config.ExecutorOptions, " "))
		}
		watchDirs := config.WatchDirs
		if len(job.WatchedDirs) > 0 {
			watchDirs = job.WatchedDirs
		}
		// The run's own lists, empty ones included, replace any a
		// surrounding run's job passed on, as the GPU and CPU counts do.
		if config.Names.WatchedDirs != "" {
			environment = append(environment, config.Names.WatchedDirs+"="+strings.Join(watchDirs, "\n"))
		}
		if config.Names.OutputSearches != "" {
			environment = append(environment, config.Names.OutputSearches+"="+job.OutputSearches)
		}
		if config.Names.GPUs != "" {
			environment = append(environment, config.Names.GPUs+"=")
		}
		if config.Names.AssumedGPUs != "" {
			environment = append(environment, config.Names.AssumedGPUs+"="+model.FormatGPUs(job.GPUs))
		}
		if config.Names.CPUs != "" {
			environment = append(environment, config.Names.CPUs+"=")
		}
		if config.Names.AssumedCPUs != "" {
			environment = append(environment, config.Names.AssumedCPUs+"="+model.FormatCPUs(job.CPUs))
		}
		for name, value := range config.Inherited {
			if _, exists := EnvironmentEntry(environment, name); !exists {
				environment = append(environment, name+"="+value)
			}
		}
		job.ProjectName = config.ProjectName
		job.InheritedEnvironment = nil
		if job.EnvMode == model.EnvModeAll {
			for name, value := range config.CallerEnvironment {
				// HTCondor's getenv leaves out a value with a line break.
				explicit := job.Executor == "ssh" || job.Executor == "condor" && strings.ContainsAny(value, "\n\r")
				if !explicit && !(job.Executor == "lsf" && executor.LSFExplicitEnvironmentVariable(name)) {
					continue
				}
				if _, exists := EnvironmentEntry(environment, name); !exists {
					job.InheritedEnvironment = append(job.InheritedEnvironment, name+"="+value)
				}
			}
		}
		if len(config.Defaults) > 0 {
			job.Environment = executor.MergeEnvironment(config.Defaults, job.Environment)
		}
		job.Environment = executor.MergeEnvironment(job.Environment, environment)
	}
}
