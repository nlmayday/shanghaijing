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

// The range forward (/range/v1/gm/<method>, so SetTestRealmNode through
// it) and the range's character creation exist only in the shjrange build.
func TestRangeForwardNotInDefaultBuild(t *testing.T) {
	files := func(pkg string, tags ...string) string {
		args := append([]string{"list", "-f", `{{join .GoFiles " "}}`}, tags...)
		out, err := exec.Command("go", append(args, pkg)...).CombinedOutput()
		if err != nil {
			t.Fatalf("go list %s %v: %v\n%s", pkg, tags, err, out)
		}
		return string(out)
	}
	tag := []string{"-tags", rangeBuildTag}
	def, rng := files("."), files(".", tag...)
	for _, f := range []string{"range_gm.go", "range_http.go"} {
		if strings.Contains(def, f) {
			t.Errorf("the default build compiles %s (the /range/v1/ routes)", f)
		}
		if !strings.Contains(rng, f) {
			t.Errorf("the %s build does not compile %s", rangeBuildTag, f)
		}
	}
	const acc = "../../internal/account"
	if strings.Contains(files(acc), "range_character.go") {
		t.Error("the default build compiles account.CreateRangeCharacter")
	}
	if !strings.Contains(files(acc, tag...), "range_character.go") {
		t.Errorf("the %s build lacks account.CreateRangeCharacter", rangeBuildTag)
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
