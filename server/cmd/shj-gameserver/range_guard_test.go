//go:build !shjrange

package main

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"testing"
)

// The local range's in-memory storage exists only in the shjrange build
// (P1-D15 red line: no asset of the local range may reach a dev-host
// database). The build that make build and make deploy produce refuses
// both ways of asking for it, before it reads anything else.
func TestRangeNotInDefaultBuild(t *testing.T) {
	var out bytes.Buffer
	err := run(context.Background(), []string{"range"}, getenvOf(devEnv(t)), &out)
	if err == nil || !strings.Contains(err.Error(), rangeBuildTag) {
		t.Errorf("range in the default build: %v", err)
	}
	env := devEnv(t)
	env[envStorage] = storageMemory
	err = run(context.Background(), []string{"serve"}, getenvOf(env), &out)
	if err == nil || !strings.Contains(err.Error(), rangeBuildTag) {
		t.Errorf("serve with %s=%s in the default build: %v", envStorage, storageMemory, err)
	}
}

// The default build does not even link the in-memory stores; the range
// build does.
func TestRangeMemstoreLinkedOnlyWithTag(t *testing.T) {
	const mem = "github.com/nlmayday/shanghaijing/server/internal/persist/memstore"
	deps := func(tags ...string) string {
		args := append([]string{"list", "-deps"}, tags...)
		out, err := exec.Command("go", append(args, ".")...).CombinedOutput()
		if err != nil {
			t.Fatalf("go list %v: %v\n%s", tags, err, out)
		}
		return string(out)
	}
	if strings.Contains(deps(), mem) {
		t.Errorf("the default build links %s", mem)
	}
	if !strings.Contains(deps("-tags", rangeBuildTag), mem) {
		t.Errorf("the %s build does not link %s", rangeBuildTag, mem)
	}
}
