package combat

import (
	"reflect"
	"testing"
)

// ApplyDamageInto gives the same result as ApplyDamage and, with buffers
// that are large enough, does not allocate (the world hot path, P1-A11).
func TestApplyDamageIntoMatchesAndReuses(t *testing.T) {
	p := testParams(t)
	targets := []TargetState{
		{HP: 5000},
		{HP: 300},
		{HP: 5000, Shields: []Shield{{ID: "b", Kind: "B", Remaining: 50, ExpiresAt: 9}, {ID: "a", Kind: "A", Remaining: 700, ExpiresAt: 3}}},
	}
	var buf ApplyBuf
	for _, tg := range targets {
		for _, final := range []int64{0, 400, 900} {
			hit := HitResult{Final: final, Raw: final + 10, Mitigated: 10, Critical: final == 900}
			want, err := ApplyDamage(p, hit, tg)
			if err != nil {
				t.Fatal(err)
			}
			got, err := ApplyDamageInto(p, hit, tg, &buf)
			if err != nil {
				t.Fatal(err)
			}
			if len(want.Target.Shields) == 0 {
				want.Target.Shields = nil
			}
			if len(got.Target.Shields) == 0 {
				got.Target.Shields = nil
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("hp %d final %d:\n got %+v\nwant %+v", tg.HP, final, got, want)
			}
		}
	}
	tg := targets[2]
	hit := HitResult{Final: 400}
	allocs := testing.AllocsPerRun(100, func() {
		if _, err := ApplyDamageInto(p, hit, tg, &buf); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("ApplyDamageInto with warm buffers: %v allocations, want 0", allocs)
	}
	if _, err := ApplyDamageInto(p, HitResult{Final: -1}, tg, &buf); err == nil {
		t.Fatal("negative damage accepted")
	}
	if _, err := ApplyDamageInto(p, hit, tg, nil); err != nil {
		t.Fatalf("nil buffer: %v", err)
	}
}
