//go:build rotari_fault_injection

package projectrun

import (
	"errors"
	"os"
)

// FaultExecuteEnv names the variable that makes a fault-injection build fail
// each accepted run with its value as the error, before it starts a job.
const FaultExecuteEnv = "ROTARI_FAULT_EXECUTE"

func init() {
	injectExecuteFault = func() error {
		if message := os.Getenv(FaultExecuteEnv); message != "" {
			return errors.New(message)
		}
		return nil
	}
}
