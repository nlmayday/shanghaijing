package baicao_test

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
	kindTargeted    contractKind = iota + 1 // aimed at the dummy at range_m: one hit of the skill row
	kindDamageField                         // ground damage area: the first tick, one interval after the commit
	kindHealField                           // ground heal area on an ally: healed one interval after the commit
	kindAlly                                // aimed at an ally at range_m: no hit, the ally gains HP or a shield
	kindSelfArea                            // around the caster: early settlement of a poisoned dummy within radius
)

type contractCase struct {
	skill  api.SkillID
	manual string
	kind   contractKind
}

func contractCases() []contractCase {
	return []contractCase{
		{"bcd_a0", manualDu, kindTargeted},
		{"bcd_a1", manualDu, kindDamageField},
		{"bcd_a2", manualHui, kindAlly},
		{"bcd_a3", manualDu, kindTargeted},
		{"bcd_d1", manualDu, kindTargeted},
		{"bcd_d2", manualDu, kindSelfArea},
		{"bcd_h1", manualHui, kindHealField},
		{"bcd_h2", manualHui, kindAlly},
	}
}

// Each of the eight skills runs on its configuration row (P2-F03 测试先行
// 1): the commit at commit_at_ms (mana spent then, not before), the mana
// cost, the cooldown from the commit, what it settles (the skill row's
// coefficient, the area row's first tick, the early settlement), and
// range_m for aimed skills (0.1 m beyond is refused).
func TestSkillContracts(t *testing.T) {
	if len(contractCases()) != len(allSkills) {
		t.Fatalf("%d cases for %d skills", len(contractCases()), len(allSkills))
	}
	for _, tc := range contractCases() {
		t.Run(string(tc.skill), func(t *testing.T) {
			r := configRow(t, string(tc.skill))
			f := fixture(t, nil)
			me := caster(f, tc.manual, 0, tc.skill)
			at := east(r.mm(t, "range_m"))
			if tc.kind == kindSelfArea {
				at = east(r.mm(t, "radius") - 500)
			}
			var target api.EntityID
			if tc.kind == kindAlly || tc.kind == kindHealField {
				target = ally(f, at)
				f.SetHP(target, maxHP(f, target)/4)
			} else {
				target = dummy(f, at)
			}
			if tc.skill == "bcd_d1" || tc.kind == kindSelfArea {
				poison(f, me, target, 3)
			}
			mpFull, t0 := f.MP(me), f.Now()
			commit := t0 + r.ms(t, "commit_at_ms")
			hp0 := f.HP(target)
			f.Cast(me, tc.skill, contractAim(tc.kind, target, at))
			if commit-t0 > tick(t) {
				f.Advance(commit - t0 - tick(t))
				if f.MP(me) != mpFull {
					t.Fatalf("mana spent before the commit at %d", commit)
				}
			}
			f.Advance(max(commit-f.Now(), tick(t)))
			if got, want := mpFull-f.MP(me), r.i64(t, "cost"); got != want {
				t.Fatalf("mana spent %d, cost %d", got, want)
			}
			if cd := r.ms(t, "cooldown_ms"); cd > 0 {
				if got := f.CooldownEnd(me, tc.skill); got != commit+cd {
					t.Fatalf("cooldown ends %d, want %d + %d", got, commit, cd)
				}
			}
			checkSettled(t, f, me, target, tc, commit, hp0)
			if tc.kind != kindSelfArea {
				outOfRange(t, tc, r.mm(t, "range_m"))
			}
		})
	}
}

func contractAim(k contractKind, target api.EntityID, at api.Vec2) combattest.Aim {
	switch k {
	case kindTargeted, kindAlly:
		return combattest.Aim{Target: target}
	case kindDamageField, kindHealField:
		return combattest.Aim{Point: at}
	}
	return combattest.Aim{}
}

// checkSettled checks what the cast settled on target.
func checkSettled(t *testing.T, f combattest.Fixture, me, target api.EntityID, tc contractCase, commit num.Millis, hp0 int64) {
	t.Helper()
	switch tc.kind {
	case kindTargeted:
		hs := hitsBy(f, me, tc.skill)
		if len(hs) != 1 || hs[0].At != max(commit, tick(t)) { // the basic attack commits on the first loop tick
			t.Fatalf("hits %+v, want one at %d", hs, commit)
		}
		coef := configRow(t, string(tc.skill)).i64(t, "coefficient_fp")
		if tc.skill == "bcd_d1" {
			coef *= 3 // three layers (TestDetonateByLayers)
		}
		if got := coefOf(t, hs[0]); got != coef {
			t.Fatalf("coefficient %d, want %d", got, coef)
		}
	case kindDamageField:
		field := configRow(t, string(tc.skill)+"_field")
		f.Advance(commit + field.ms(t, "tick_interval_ms") - f.Now())
		hs := hitsBy(f, me, tc.skill)
		if len(hs) != 1 || hs[0].At != commit+field.ms(t, "tick_interval_ms") || coefOf(t, hs[0]) != field.i64(t, "coefficient_fp") {
			t.Fatalf("field hits %+v", hs)
		}
	case kindHealField:
		f.Advance(commit + configRow(t, string(tc.skill)+"_field").ms(t, "tick_interval_ms") - f.Now() - tick(t))
		if f.HP(target) != hp0 {
			t.Fatal("healed before the first tick")
		}
		f.Advance(tick(t))
		if f.HP(target) <= hp0 {
			t.Fatal("not healed at the first tick")
		}
	case kindAlly:
		if len(hitsBy(f, me, tc.skill)) != 0 {
			t.Fatal("an ally skill hit")
		}
		if f.HP(target) <= hp0 && f.Shield(target) == 0 {
			t.Fatal("the ally gained neither HP nor a shield")
		}
	case kindSelfArea:
		if len(hitsBy(f, me, tc.skill)) != 0 || len(earlyHits(f, target, rowPoison)) != 1 {
			t.Fatalf("hits %+v", f.Hits())
		}
	}
}

// outOfRange: a target (or ground point) 0.1 m beyond range_m is refused.
func outOfRange(t *testing.T, tc contractCase, rng num.Millimetres) {
	t.Helper()
	rec := &refusals{TB: t}
	f := combattest.New(rec, combattest.Options{Registry: registry(t, nil)})
	me := caster(f, tc.manual, 0, tc.skill)
	at := east(rng + 100)
	var target api.EntityID
	if tc.kind == kindAlly || tc.kind == kindHealField {
		target = ally(f, at)
	} else {
		target = dummy(f, at)
	}
	if tc.skill == "bcd_d1" {
		poison(f, me, target, 3)
	}
	f.Cast(me, tc.skill, contractAim(tc.kind, target, at))
	if len(rec.msgs) != 1 || !strings.Contains(rec.msgs[0], "OUT_OF_RANGE") {
		t.Fatalf("cast 0.1 m beyond range_m: %v", rec.msgs)
	}
}
