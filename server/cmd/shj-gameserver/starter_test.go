package main

import (
	"context"
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

type recEnsurer struct {
	calls *[]string
	err   error
}

func (r recEnsurer) EnsureAssets(context.Context, int64, int64) error {
	*r.calls = append(*r.calls, "backfill")
	return r.err
}

// ISS-305①: on a character's first view or command in the process, the
// initial containers are back-filled first, then the starter weapon is
// granted (old characters such as wire included). A failed back-fill fails
// the request and skips the grant; a failed grant is logged and never
// blocks entry.
func TestStarterEnsurer(t *testing.T) {
	var calls []string
	grant := func(_ context.Context, c, a int64) error {
		calls = append(calls, "starter")
		if c == 13 {
			return errors.New("bag full")
		}
		return nil
	}
	e := starterEnsurer{base: recEnsurer{calls: &calls}, grant: grant, log: log.Discard()}
	if err := e.EnsureAssets(context.Background(), 11, 1); err != nil || len(calls) != 2 || calls[0] != "backfill" || calls[1] != "starter" {
		t.Fatalf("err %v, calls %v", err, calls)
	}
	calls = nil
	if err := e.EnsureAssets(context.Background(), 13, 1); err != nil {
		t.Errorf("a failed grant blocked entry: %v", err)
	}
	calls = nil
	failing := starterEnsurer{base: recEnsurer{calls: &calls, err: errors.New("db down")}, grant: grant, log: log.Discard()}
	if err := failing.EnsureAssets(context.Background(), 11, 1); err == nil || len(calls) != 1 {
		t.Errorf("back-fill failure: err %v, calls %v", err, calls)
	}
}
