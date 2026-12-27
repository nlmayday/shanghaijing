package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// waitReady polls until probe succeeds, and on timeout reports the last
// probe error (总指挥 2026-12-27: flaky waits poll a condition, not a fixed sleep).
func TestWaitReadyPollsUntilProbeSucceeds(t *testing.T) {
	calls := 0
	err := waitReady(time.Second, time.Millisecond, func() error {
		calls++
		if calls < 3 {
			return fmt.Errorf("not yet %d", calls)
		}
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("waitReady = %v after %d probes, want nil after 3", err, calls)
	}
}

func TestWaitReadyTimeoutCarriesLastError(t *testing.T) {
	n := 0
	err := waitReady(20*time.Millisecond, time.Millisecond, func() error {
		n++
		return fmt.Errorf("refused #%d", n)
	})
	if err == nil {
		t.Fatal("waitReady succeeded with a probe that always fails")
	}
	if want := fmt.Sprintf("refused #%d", n); !strings.Contains(err.Error(), want) {
		t.Fatalf("timeout error %q does not carry the last probe error %q", err, want)
	}
	if !errors.Is(err, errNotReady) {
		t.Fatalf("timeout error %q is not errNotReady", err)
	}
}
