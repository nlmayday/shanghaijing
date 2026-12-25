package combattest

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// The book reads the AI choice fields: ai_priority (signature skills 1,
// rank attacks the default 0), the default ai_weight 1 and the boss phase
// of ai_tags boss_phase.N.
func TestBookReadsAIChoice(t *testing.T) {
	f := New(t, Options{Seed: 1}).(*fixture)
	for id, want := range map[string]cast.AIChoice{
		"n01_slash_m104": {Priority: 0, Weight: 1},
		"e01_m104":       {Priority: 1, Weight: 1},
		"w01_field_m108": {Priority: 1, Weight: 1, Phase: 3},
		"w02_tide_m208":  {Priority: 1, Weight: 1, Phase: 3},
	} {
		en, ok := f.book.Entry(build.SkillID(id))
		if !ok || en.AI != want {
			t.Errorf("%s AI choice %+v (%v), want %+v", id, en.AI, ok, want)
		}
	}
}

// Monster skill rotation on the formal configuration (总指挥 2026-12-25,
// ISS-316): the elite m104 casts its rank attack N01 and its signature E01
// fan smash (10 §4), and E01 goes through the cast state machine's windup
// with its warning shape (the CastStarted telegraph) before it deals damage.
func TestEliteCastsSignatureSkillWithTelegraph(t *testing.T) {
	const (
		basic api.SkillID = "n01_slash_m104"
		smash api.SkillID = "e01_m104"
	)
	g := New(t, Options{Seed: 1})
	f := g.(*fixture)
	me := f.Caster(CasterSpec{Class: "qmj", Node: 20})
	mob := f.Monster("m104", bitingDistance)
	var warnedAt num.Millis = -1
	for f.Now() < 20_000 && f.HP(me) > 0 {
		f.Advance(50)
		e := f.ent(mob)
		if warnedAt < 0 && e.Cast.Active && api.SkillID(e.Cast.Skill) == smash && e.Cast.Warning != nil {
			warnedAt = f.Now()
		}
	}
	var firstSmash num.Millis = -1
	sawBasic := false
	for _, h := range f.Hits() {
		if h.Source != mob {
			continue
		}
		switch h.Ref.Skill {
		case basic:
			sawBasic = true
		case smash:
			if firstSmash < 0 {
				firstSmash = h.At
			}
		}
	}
	if !sawBasic || firstSmash < 0 {
		t.Fatalf("m104 hits: basic %v, first smash at %d; want both skills to hit", sawBasic, firstSmash)
	}
	if warnedAt < 0 || warnedAt >= firstSmash {
		t.Fatalf("smash warning seen at %d, first smash hit at %d: want the telegraph during the windup first", warnedAt, firstSmash)
	}
	if e := f.ent(mob); e.Kind != entity.Monster {
		t.Fatalf("entity %d kind %d", mob, e.Kind)
	}
}
