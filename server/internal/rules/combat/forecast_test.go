package combat

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// pinnedStream draws a fixed attack position u and a fixed outcome for
// every chance (the test's own stand-in for an extreme roll).
type pinnedStream struct {
	u   float64
	hit bool
}

func (s pinnedStream) Uint64() uint64          { return 0 }
func (s pinnedStream) Uint64N(uint64) uint64   { return 0 }
func (s pinnedStream) IntN(int) int            { return 0 }
func (s pinnedStream) Float64() float64        { return s.u }
func (s pinnedStream) Chance(_, _ uint64) bool { return s.hit }
func (s pinnedStream) WeightedPick([]uint64) (int, error) {
	return 0, nil
}
func (s pinnedStream) Audit() rng.Audit { return rng.Audit{Purpose: rng.Combat} }

// pinnedStreams: attack at u, crit as given, never blocked.
type pinnedStreams struct {
	u    float64
	crit bool
}

func (p pinnedStreams) Combat(_, _ uint64, tag string) rng.Stream {
	switch tag {
	case TagAttack:
		return pinnedStream{u: p.u}
	case TagCrit:
		return pinnedStream{hit: p.crit}
	}
	return pinnedStream{}
}
func (p pinnedStreams) Loot(_, _ uint64) rng.Stream { return pinnedStream{} }
func (p pinnedStreams) Gen(_, _ uint64) rng.Stream  { return pinnedStream{} }

// The forecast range of one hit (技能提示预计伤害): the low end is the
// pipeline at the lowest attack sample without a crit, the high end at the
// highest sample with a crit when the attacker can crit at all; the target
// is a bare standard target (no defense, reduction or vulnerability), so
// the range is "未计目标防御" as SkillDisplay states.
func TestSkillDamageRange(t *testing.T) {
	p := testParams(t)
	cases := []struct {
		name   string
		stats  map[attr.StatID]int64
		scene  SceneType
		coef   num.RatioFP
		flat   int64
		lo, hi int64
	}{
		{"spread, crit and bonus", map[attr.StatID]int64{attr.StatAtkMin: 80, attr.StatAtkMax: 120, attr.StatCritChance: 2000,
			attr.StatCritMult: 15000, attr.StatDamageBonus: 1000}, ScenePVE, 16000, 0, 140, 316},
		{"no crit chance: high end without crit", map[attr.StatID]int64{attr.StatAtkMin: 80, attr.StatAtkMax: 120,
			attr.StatCritMult: 15000, attr.StatDamageBonus: 1000}, ScenePVE, 16000, 0, 140, 211},
		{"flat value only", map[attr.StatID]int64{attr.StatAtkMin: 80, attr.StatAtkMax: 120, attr.StatCritChance: 500,
			attr.StatCritMult: 15000}, ScenePVE, 0, 50, 50, 75},
		{"PVP scene coefficient", map[attr.StatID]int64{attr.StatAtkMin: 100, attr.StatAtkMax: 100}, ScenePVP, 10000, 0, 90, 90},
		{"no damage", map[attr.StatID]int64{attr.StatAtkMin: 100, attr.StatAtkMax: 200, attr.StatCritChance: 5000,
			attr.StatCritMult: 20000}, ScenePVE, 0, 0, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			atk := snap(3, c.stats)
			lo, hi, err := SkillDamageRange(p, atk, c.scene, c.coef, c.flat)
			if err != nil {
				t.Fatal(err)
			}
			if lo != c.lo || hi != c.hi {
				t.Fatalf("range [%d, %d], want [%d, %d]", lo, hi, c.lo, c.hi)
			}
			if c.coef == 0 && c.flat == 0 {
				return
			}
			// The same input through the one damage pipeline, rolls pinned at
			// the two extremes, against the bare standard target.
			crit := critTerms(p.CritCap, &atk, &attr.Snapshot{}).Chance > 0
			for _, w := range []struct {
				s    pinnedStreams
				want int64
			}{{pinnedStreams{u: 0}, lo}, {pinnedStreams{u: 1, crit: crit}, hi}} {
				got, err := ResolveHit(p, HitInput{Attacker: atk, TargetAnchors: anchorsK(100), Coefficient: c.coef,
					FlatDamage: c.flat, Scene: c.scene, CanCrit: true}, w.s)
				if err != nil {
					t.Fatal(err)
				}
				if got.Final != w.want {
					t.Fatalf("pipeline at %+v gives %d, forecast %d", w.s, got.Final, w.want)
				}
			}
		})
	}
}

func TestSkillDamageRangeRejects(t *testing.T) {
	p := testParams(t)
	bad := snap(1, map[attr.StatID]int64{attr.StatAtkMin: 120, attr.StatAtkMax: 80})
	if _, _, err := SkillDamageRange(p, bad, ScenePVE, 10000, 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("inverted attack range: err %v", err)
	}
	ok := snap(1, map[attr.StatID]int64{attr.StatAtkMin: 80, attr.StatAtkMax: 120})
	if _, _, err := SkillDamageRange(p, ok, SceneType("NOPE"), 10000, 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown scene: err %v", err)
	}
}

func BenchmarkSkillDamageRange(b *testing.B) {
	p := testParams(b)
	atk := snap(1, map[attr.StatID]int64{attr.StatAtkMin: 80, attr.StatAtkMax: 120, attr.StatCritChance: 2000, attr.StatCritMult: 15000})
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := SkillDamageRange(p, atk, ScenePVE, 16000, 0); err != nil {
			b.Fatal(err)
		}
	}
}
