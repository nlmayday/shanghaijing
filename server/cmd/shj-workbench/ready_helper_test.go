package main

import (
	"errors"
	"fmt"
	"time"
)

// readyTimeout bounds how long a test waits for the service to come up
// (总指挥 2026-12-27: poll readiness up to 30 s instead of a fixed 10 s wait).
const readyTimeout = 30 * time.Second

var errNotReady = errors.New("service not ready")

// waitReady calls probe every interval until it returns nil or timeout
// passes; the timeout error wraps errNotReady and carries the last probe error.
func waitReady(timeout, interval time.Duration, probe func() error) error {
	deadline := time.Now().Add(timeout)
	for {
		err := probe()
		if err == nil {
			return nil
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("%w after %v: last error: %v", errNotReady, timeout, err)
		}
		time.Sleep(interval)
	}
}
