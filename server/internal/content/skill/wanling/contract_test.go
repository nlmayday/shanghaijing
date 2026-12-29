package wanling_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// contractKind is how a contract case casts and what it settles.
type contractKind uint8

const (
	kindTargeted contractKind = iota + 1 // aimed at the dummy at range_m
	kindGround                           // aimed at the dummy's point at range_m
	kindField                            // ground area: the first tick settles the field row
	kindDash                             // directional displacement, no hit
	kindSelf                             // recast skill on self, no hit
)

type contractCase struct {
	skill  api.SkillID
	manual string
	kind   contractKind
}

func contractCases() []contractCase {
	return []contractCase{
		{"wly_a0", manualQi, kindTargeted},
		{"wly_a1", manualQi, kindTargeted},
		{"wly_a2", manualFeng, kindGround},
		{"wly_a3", manualFeng, kindDash},
		{"wly_q1", manualQi, kindTargeted},
		{"wly_q2", manualQi, kindTargeted},
		{"wly_f1", manualFeng, kindField},
		{"wly_f2", manualFeng, kindSelf},
	}
}

// Each of the eight skills runs on its configuration row (P2-F04 测试先行
// 1): the commit at commit_at_ms, the mana cost, the cooldown from the
// commit (乘风返影: from the end of its recast window, ISS-353), the
// coefficient of the settled hit (风缚场: its field row's first tick one
// interval after the commit), the displacement of 御风步, and range_m for
// targeted and ground skills (0.1 m beyond is refused).
func TestSkillContracts(t *testing.T) {
	if len(contractCases()) != len(allSkills) {
		t.Fatalf("%d cases for %d skills", len(contractCases()), len(allSkills))
	}
	for _, tc := range contractCases() {
		t.Run(string(tc.skill), func(t *testing.T) {
			r := configRow(t, string(tc.skill))
			// 灵弹 (cost 0) is remapped to mark its target, for 万灵同契's
			// start condition (总指挥裁定 ISS-374) at full mana.
			opts := combattest.Options{Registry: registry(t, map[api.BehaviorID]api.SkillBehavior{"test_mark": targetApply{"wly_q1_mark"}})}
			if tc.skill == "wly_q2" {
				opts.Behaviors = map[api.SkillID]api.BehaviorID{"wly_a0": "test_mark"}
			}
			f := combattest.New(t, opts)
			me := caster(f, tc.manual, 0, tc.skill)
			at := east(2000)
			if tc.kind == kindDash {
				at = north(2000) // off the dash line: DASH stops at the first enemy (DEC-2026-141①)
			}
			if tc.kind == kindTargeted && r["range_m"] != "null" || tc.kind == kindGround || tc.kind == kindField {
				at = east(r.mm(t, "range_m"))
			}
			d := dummy(f, at)
			if tc.skill == "wly_q2" {
				castAt(t, f, me, "wly_a0", combattest.Aim{Target: d})
			}
			mpFull, t0 := f.MP(me), f.Now()
			commit := t0 + r.ms(t, "commit_at_ms")
			f.Cast(me, tc.skill, contractAim(tc.kind, d, at))
			f.Advance(max(commit-t0, tick(t)))
			if got, want := mpFull-f.MP(me), r.i64(t, "cost"); got != want {
				t.Fatalf("mana spent %d, cost %d", got, want)
			}
			checkCooldown(t, f, me, tc, commit)
			checkSettled(t, f, me, tc, commit, t0)
			if r["range_m"] != "null" && (tc.kind == kindTargeted || tc.kind == kindGround || tc.kind == kindField) {
				outOfRange(t, tc, r.mm(t, "range_m"))
			}
		})
	}
}

func contractAim(k contractKind, d api.EntityID, at api.Vec2) combattest.Aim {
	switch k {
	case kindTargeted:
		return combattest.Aim{Target: d}
	case kindGround, kindField:
		return combattest.Aim{Point: at}
	case kindDash:
		return combattest.Aim{Facing: 0}
	}
	return combattest.Aim{}
}

// checkCooldown: the cooldown runs cooldown_ms from the commit; 乘风返影's
// starts when its recast window (its return-point row's duration) ends.
func checkCooldown(t *testing.T, f combattest.Fixture, me api.EntityID, tc contractCase, commit num.Millis) {
	t.Helper()
	cd := configRow(t, string(tc.skill)).ms(t, "cooldown_ms")
	if cd == 0 {
		return
	}
	start := commit
	if tc.kind == kindSelf {
		window := configRow(t, "wly_f2_return_point").ms(t, "duration_ms")
		f.Advance(commit + window - f.Now())
		start = commit + window
	}
	if got := f.CooldownEnd(me, tc.skill); got != start+cd {
		t.Fatalf("cooldown ends %d, want %d + %d", got, start, cd)
	}
}

// checkSettled checks the hit (or displacement) the cast settled.
func checkSettled(t *testing.T, f combattest.Fixture, me api.EntityID, tc contractCase, commit, t0 num.Millis) {
	t.Helper()
	r := configRow(t, string(tc.skill))
	switch tc.kind {
	case kindDash:
		if got, want := f.Position(me).X-origin.X, r.mm(t, "displacement_m"); got != want {
			t.Fatalf("moved %d, displacement_m %d", got, want)
		}
		return
	case kindSelf:
		if n := len(hitsBy(f, me, tc.skill)); n != 0 {
			t.Fatalf("%d hits from a self skill", n)
		}
		return
	}
	wantAt, coef := max(commit, t0+tick(t)), r.i64(t, "coefficient_fp")
	if tc.kind == kindField {
		field := configRow(t, "wly_f1_field")
		wantAt = commit + field.ms(t, "tick_interval_ms")
		coef = field.i64(t, "coefficient_fp")
		f.Advance(wantAt - f.Now())
	}
	hs := hitsBy(f, me, tc.skill)
	if len(hs) == 0 {
		t.Fatal("no hit")
	}
	if hs[0].At != wantAt {
		t.Fatalf("first hit at %d, want %d", hs[0].At, wantAt)
	}
	if got := coefOf(t, hs[0]); got != coef {
		t.Fatalf("coefficient %d, row %d", got, coef)
	}
}

// outOfRange: a target (or ground point) 0.1 m beyond range_m is refused.
func outOfRange(t *testing.T, tc contractCase, rng num.Millimetres) {
	t.Helper()
	rec := &refusals{TB: t}
	f := combattest.New(rec, combattest.Options{Registry: registry(t, nil)})
	me := caster(f, tc.manual, 0, tc.skill)
	at := east(rng + 100)
	d := dummy(f, at)
	f.Cast(me, tc.skill, contractAim(tc.kind, d, at))
	if len(rec.msgs) != 1 || !strings.Contains(rec.msgs[0], "OUT_OF_RANGE") {
		t.Fatalf("cast 0.1 m beyond range_m: %v", rec.msgs)
	}
}
