package ai_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

type flat struct{}

func (flat) Size() geom.Pt                    { return geom.Pt{X: 1 << 40, Y: 1 << 40} }
func (flat) Standable(geom.Pt) bool           { return true }
func (flat) SegmentBlocked(_, _ geom.Pt) bool { return false }

// host is a map of entities; casts always start nowhere.
type host struct{ ents *entity.Table }

func (h host) All() []*entity.Entity                          { return h.ents.All() }
func (h host) Entity(id entity.ID) (*entity.Entity, bool)     { return h.ents.Get(id) }
func (host) InSafeZone(geom.Pt) bool                          { return false }
func (host) SkillRange(build.SkillID) (num.Millimetres, bool) { return 2000, true }
func (host) Cast(*entity.Entity, build.SkillID, entity.ID) bool {
	return false
}
func (host) Abort(*entity.Entity)              {}
func (host) Engaged(_, _ *entity.Entity)       {}
func (host) Place(e *entity.Entity, p geom.Pt) { e.Move.Place(p) }

func TestRulesValidate(t *testing.T) {
	if err := ai.DefaultRules.Validate(); err != nil {
		t.Fatal(err)
	}
	r := ai.DefaultRules
	r.Budget = 0
	if _, err := ai.New(r, flat{}, nil); err == nil {
		t.Fatal("zero budget accepted")
	}
}

// With a budget of 2 decisions a tick, four monsters that each see a
// player are pulled two per tick, round robin.
func TestDecisionBudget(t *testing.T) {
	r := ai.DefaultRules
	r.Budget = 2
	b, err := ai.New(r, flat{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := host{ents: entity.NewTable()}
	var mobs []*entity.Entity
	for i := range int64(4) {
		at := geom.Pt{X: i * 100_000, Y: 0}
		if _, err := h.ents.Add(entity.Entity{Kind: entity.Player, Character: port.CharacterID(1 + i), Alive: true, Move: move.NewMover(geom.Pt{X: at.X + 5000}, 0, 0)}); err != nil {
			t.Fatal(err)
		}
		m, err := h.ents.Add(entity.Entity{Kind: entity.Monster, Alive: true, Home: entity.Home{Pos: at},
			Mob: entity.Mob{Aggro: 8000, Leash: 20_000, Skill: "n01_bite"}, Move: move.NewMover(at, 0, 0)})
		if err != nil {
			t.Fatal(err)
		}
		mobs = append(mobs, m)
	}
	count := func() (n int) {
		for _, m := range mobs {
			if m.Mob.State == entity.MobChase {
				n++
			}
		}
		return n
	}
	b.Step(h, 50)
	if n := count(); n != 2 {
		t.Fatalf("%d monsters decided in the first tick, want 2", n)
	}
	b.Step(h, 100)
	if n := count(); n != 4 {
		t.Fatalf("%d monsters decided after two ticks, want 4", n)
	}
}
