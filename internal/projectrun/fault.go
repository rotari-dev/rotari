package projectrun

// injectExecuteFault, when set, runs in Execute after the run's jobs and
// selection are known and before any job is dispatched; an error it returns
// fails the accepted run there. Only a binary built with the
// rotari_fault_injection tag sets it (fault_injection.go), so conformance
// tests can fail an accepted run that planning cannot refuse.
var injectExecuteFault func() error
