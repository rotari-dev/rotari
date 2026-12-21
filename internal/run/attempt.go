package run

import (
	"github.com/rotari-dev/rotari/internal/executor"
)

// configuredExecutor is jobExecutor configured for one run: its settings,
// and warnf, when set, for the executor's warnings.
func configuredExecutor(jobExecutor executor.JobExecutor, settings executor.RunSettings, warnf func(string, ...any)) executor.JobExecutor {
	if configurer, ok := jobExecutor.(executor.RunSettingsConfigurer); ok {
		jobExecutor = configurer.WithRunSettings(settings)
	}
	if configurer, ok := jobExecutor.(executor.WarningConfigurer); ok && warnf != nil {
		jobExecutor = configurer.WithWarnf(warnf)
	}
	return jobExecutor
}

// ConfiguredExecutor is configuredExecutor for an executor a run uses
// outside its dispatcher, such as one it reattaches to.
func ConfiguredExecutor(jobExecutor executor.JobExecutor, settings executor.RunSettings, warnf func(string, ...any)) executor.JobExecutor {
	return configuredExecutor(jobExecutor, settings, warnf)
}
