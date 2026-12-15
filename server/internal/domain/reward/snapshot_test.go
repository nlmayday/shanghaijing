package reward_test

import (
	"testing"
)

// Snapshots round-trip, and a snapshot that cannot be granted is refused
// rather than guessed at: an unknown bundle at accept, a snapshot that is
// not JSON or names another bundle, and a row without a snapshot whose
// bundle is no longer configured (总指挥 2026-12-15 option b).
func TestSnapshotRefusals(t *testing.T) {
	r := rulesWith(t, bundles(testBundles(t)...))
	if s, err := r.RewardSnapshot(""); err != nil || string(s) != "{}" {
		t.Errorf("no bundle: %s %v", s, err)
	}
	if _, err := r.RewardSnapshot("rb_missing"); err == nil {
		t.Error("snapshot of an unknown bundle accepted")
	}
	raw, err := r.RewardSnapshot("rb_e")
	if err != nil {
		t.Fatal(err)
	}
	b, n, err := r.Thaw("rb_e", raw)
	want, _ := r.Bundle("rb_e")
	if err != nil || n != 0 || b.Ref() != want.Ref() || len(b.Equipment) != 1 || len(b.Awaiting) != 1 ||
		b.Cultivation != want.Cultivation || b.SpiritStone != want.SpiritStone {
		t.Errorf("round trip %+v %d %v, want %+v", b, n, err, want)
	}
	if b, n, err := r.Thaw("", []byte("{}")); err != nil || n != 0 || b.ID != "" {
		t.Errorf("no bundle thawed to %+v %d %v", b, n, err)
	}
	for name, c := range map[string]struct {
		bundle string
		raw    string
	}{
		"not JSON":                         {"rb_e", `{"id":`},
		"names another bundle":             {"rb_e", `{"id":"rb_l"}`},
		"no snapshot, bundle unconfigured": {"rb_missing", `{}`},
	} {
		if _, _, err := r.Thaw(c.bundle, []byte(c.raw)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
