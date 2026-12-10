//go:build unix

package persisttest

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// tryLockFile opens path and takes an exclusive flock on it without
// waiting. The lock belongs to the open file: another process, or another
// open of the same file in this process, is refused until it is closed.
func tryLockFile(path string) (*os.File, bool, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, false, fmt.Errorf("slot file: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("slot lock %s: %w", path, err)
	}
	return f, true, nil
}
