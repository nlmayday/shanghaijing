package combat

import (
	"errors"
	"slices"
	"testing"
)

// LookupStatus exposes the dictionary row; unregistered IDs are an error.
func TestLookupStatus(t *testing.T) {
	p := testParams(t)
	d, err := LookupStatus(p, "POISON_DOT")
	if err != nil || d.Category != CategoryDOT || d.Stack != StackLayers || d.MaxStacks != 3 {
		t.Fatalf("POISON_DOT row %+v, %v", d, err)
	}
	if _, err := LookupStatus(p, "NOPE"); !errors.Is(err, ErrUnknownStatus) {
		t.Fatalf("unregistered status: %v", err)
	}
}

// 02_requirements/04 §7.3 (蚀骨引 clears 毒蚀), §5.3 (consumed resources):
// consuming removes the instance of one source only, whole; other sources'
// groups stay (DEC-2026-084). The input is not modified.
func TestConsumeStatus(t *testing.T) {
	p := testParams(t)
	cur := []ActiveStatus{
		{StatusID: "POISON_DOT", Source: "a", Stacks: 3, ExpiresAt: 6000},
		{StatusID: "POISON_DOT", Source: "b", Stacks: 2, ExpiresAt: 7000},
		{StatusID: "SWORD_QI", Source: "a", Stacks: 1, ExpiresAt: 5000},
	}
	before := slices.Clone(cur)
	out, gone, ok, err := ConsumeStatus(p, cur, "POISON_DOT", "a")
	if err != nil || !ok || gone.Stacks != 3 || gone.Source != "a" {
		t.Fatalf("consumed %+v ok=%v err=%v", gone, ok, err)
	}
	if len(out) != 2 || out[0].Source != "b" || out[1].StatusID != "SWORD_QI" {
		t.Fatalf("left %+v", out)
	}
	if !slices.Equal(cur, before) {
		t.Fatal("input modified")
	}
	same, _, ok, err := ConsumeStatus(p, out, "POISON_DOT", "c")
	if err != nil || ok || len(same) != 2 {
		t.Fatalf("absent source: %+v ok=%v err=%v", same, ok, err)
	}
	if _, _, _, err := ConsumeStatus(p, cur, "NOPE", "a"); !errors.Is(err, ErrUnknownStatus) {
		t.Fatalf("unregistered status: %v", err)
	}
}

// DEC-2026-086 (04 §7.3, 05 §7.0.1): 毒蚀 ends by being consumed (蚀骨引
// clears its layers); a status without the CONSUMED end rule cannot be
// consumed, whether the source holds an instance or not.
func TestConsumeStatusNeedsConsumedEndRule(t *testing.T) {
	p := testParams(t)
	d, err := LookupStatus(p, "POISON_DOT")
	if err != nil || !slices.Contains(d.EndRules, EndConsumed) {
		t.Fatalf("POISON_DOT end rules %v (%v), want CONSUMED", d.EndRules, err)
	}
	cur := []ActiveStatus{{StatusID: "MARK", Source: "a", Stacks: 1, ExpiresAt: 5000}}
	if _, _, ok, err := ConsumeStatus(p, cur, "MARK", "a"); !errors.Is(err, ErrNotConsumable) || ok {
		t.Fatalf("consumed MARK: ok=%v err=%v", ok, err)
	}
	if _, _, _, err := ConsumeStatus(p, nil, "SLOW", "a"); !errors.Is(err, ErrNotConsumable) {
		t.Fatalf("consumed absent SLOW: %v", err)
	}
}

// 05 §6.2: a shield ends at its absolute expiry (ExpiresAt ≤ now); a zero
// expiry never ends by time. Nothing expiring allocates nothing.
func TestExpireShields(t *testing.T) {
	st := TargetState{HP: 100, Shields: []Shield{
		{ID: "x", Kind: "k1", Remaining: 10, ExpiresAt: 1000},
		{ID: "y", Kind: "k2", Remaining: 20, ExpiresAt: 2000},
		{ID: "z", Kind: "k3", Remaining: 30},
	}}
	before := slices.Clone(st.Shields)
	out := ExpireShields(st, 1000)
	if out.HP != 100 || len(out.Shields) != 2 || out.Shields[0].ID != "y" || out.Shields[1].ID != "z" {
		t.Fatalf("after 1000: %+v", out)
	}
	if !slices.Equal(st.Shields, before) {
		t.Fatal("input modified")
	}
	if out := ExpireShields(st, 5000); len(out.Shields) != 1 || out.Shields[0].ID != "z" {
		t.Fatalf("after 5000: %+v", out)
	}
	if n := testing.AllocsPerRun(100, func() { _ = ExpireShields(st, 500) }); n != 0 {
		t.Fatalf("no expiry allocated %v times", n)
	}
}
