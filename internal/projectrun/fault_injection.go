//go:build rotari_fault_injection

package projectrun

import (
	"errors"
	"os"
)

// Variables that make a fault-injection build, in each accepted run before
// it starts a job, report a warning, fail, or crash the coordinator with an
// unrecovered panic in another goroutine, with their values.
const (
	FaultExecuteEnv = "ROTARI_FAULT_EXECUTE"
	FaultWarningEnv = "ROTARI_FAULT_WARNING"
	FaultCrashEnv   = "ROTARI_FAULT_CRASH"
)

func init() {
	injectExecuteFault = func() (string, error) {
		if message := os.Getenv(FaultCrashEnv); message != "" {
			go func() { panic(message) }()
			select {}
		}
		var err error
		if message := os.Getenv(FaultExecuteEnv); message != "" {
			err = errors.New(message)
		}
		return os.Getenv(FaultWarningEnv), err
	}
}
