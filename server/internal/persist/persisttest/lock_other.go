//go:build !unix

package persisttest

import (
	"fmt"
	"os"
)

// Without flock (non-unix hosts, not used for development) the slots do not
// limit anything: every attempt is granted. The pool size still applies.
func tryLockFile(path string) (*os.File, bool, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, false, fmt.Errorf("slot file: %w", err)
	}
	return f, true, nil
}
