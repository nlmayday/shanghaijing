package main

import "errors"

// exitSetupFailed is the process exit code of a start that cannot work as
// configured (the local range's settings, test character or listen
// addresses): tools/range/supervise.sh holds on it instead of starting the
// server again in a loop (78 is EX_CONFIG).
const exitSetupFailed = 78

// setupError marks an error of the start-up, before the server serves.
type setupError struct{ err error }

func (e setupError) Error() string { return e.err.Error() }
func (e setupError) Unwrap() error { return e.err }

// exitCodeFor is the process exit code of a run that returned err.
func exitCodeFor(err error) int {
	var se setupError
	if errors.As(err, &se) {
		return exitSetupFailed
	}
	return 1
}
