// Package conformance checks invariants from contracts/README.md against the
// built rotari binary and its Web API, from outside the code.
//
// It holds only tests and imports only the standard library and its harness,
// conformance/support. The harness and the contract groups in subdirectories
// may import internal packages to prepare or read state, but run the behavior
// under test from outside: a failing test means user-visible behavior changed,
// not that code was reorganized. See README.md. TestMain builds
// cmd/rotari once; each test gets its own base directory, master directory,
// home, and config directories, with no ROTARI_* variable inherited.
package conformance
