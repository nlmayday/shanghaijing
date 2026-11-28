package buildinfo

import (
	"strings"
	"testing"
)

func TestDefaultsAreExplicit(t *testing.T) {
	got := Get()
	for name, v := range map[string]string{"commit": got.Commit, "built_at": got.BuiltAt, "config_hash": got.ConfigHash} {
		if v == "" {
			t.Fatalf("%s is empty; unset values must read %q", name, Unknown)
		}
	}
}

func TestLinkerValues(t *testing.T) {
	old := [3]string{commit, builtAt, configHash}
	t.Cleanup(func() { commit, builtAt, configHash = old[0], old[1], old[2] })
	commit, builtAt, configHash = "abc123", "2026-11-28T00:00:00Z", strings.Repeat("f", 64)

	got := Get()
	if got.Commit != "abc123" || got.BuiltAt != "2026-11-28T00:00:00Z" || got.ConfigHash != strings.Repeat("f", 64) {
		t.Fatalf("Get() = %+v", got)
	}
	s := got.String()
	for _, want := range []string{"commit=abc123", "built_at=2026-11-28T00:00:00Z", "config_hash=ffffffffffff"} {
		if !strings.Contains(s, want) {
			t.Fatalf("String() = %q, missing %q", s, want)
		}
	}
}
