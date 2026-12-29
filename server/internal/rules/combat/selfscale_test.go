package combat

import "testing"

// A self-cast stat buff with the PVP self-effect scale is halved when its
// caster is in player combat, or in a scene that always scales; a buff on
// someone else never is (05 §6.5, DEC-2026-073; 04 §6.2 金身诀 12.5%).
func TestSelfScaledStat(t *testing.T) {
	p := Params{Heal: HealParams{PVPSelfEffect: 5000}, Scenes: []SceneModifier{{Scene: ScenePVE}, {Scene: ScenePVP}}}
	cases := []struct {
		self, pvp bool
		want      bool
	}{{true, true, true}, {true, false, false}, {false, true, false}}
	for _, c := range cases {
		got, err := SelfEffectScaled(p, ScenePVE, c.self, c.pvp)
		if err != nil || got != c.want {
			t.Errorf("self %v pvp %v: %v %v, want %v", c.self, c.pvp, got, err, c.want)
		}
	}
	if got := SelfScaledStat(p, 2500); got != 1250 {
		t.Fatalf("scaled 2500 → %d, want 1250", got)
	}
	if got := SelfScaledStat(p, 2501); got != 1250 {
		t.Fatalf("scaled 2501 → %d, want 1250 (floor)", got)
	}
}
