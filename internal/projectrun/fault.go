package projectrun

// injectExecuteFault, when set, runs in Execute after the run's jobs and
// selection are known and before any job is dispatched: a warning it
// returns is reported as the run's warning, and an error fails the accepted
// run there. Only a binary built with the rotari_fault_injection tag sets
// it (fault_injection.go), so conformance tests can reach what no input
// should: a failure after acceptance, a warning of the run itself, and a
// coordinator crash.
var injectExecuteFault func() (warning string, err error)
