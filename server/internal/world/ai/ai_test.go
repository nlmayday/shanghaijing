package ai_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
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

// host is a map of entities; casts always start nowhere. entered, when
// set, records the boss phases entered.
type host struct {
	ents    *entity.Table
	entered *[]phaseEntry
}

// phaseEntry is one PhaseEntered call.
type phaseEntry struct {
	phase, count uint8
	threshold    num.BPS
}

func (h host) PhaseEntered(_ *entity.Entity, phase, count uint8, threshold num.BPS) {
	if h.entered != nil {
		*h.entered = append(*h.entered, phaseEntry{phase, count, threshold})
	}
}

func (h host) All() []*entity.Entity                      { return h.ents.All() }
func (h host) Entity(id entity.ID) (*entity.Entity, bool) { return h.ents.Get(id) }
func (host) InSafeZone(geom.Pt) bool                      { return false }
func (host) SightBlocked(_, _ geom.Pt) bool               { return false }
func (host) SkillInfo(build.SkillID) (ai.SkillInfo, bool) {
	return ai.SkillInfo{Range: 2000, Weight: 1}, true
}
func (host) Cast(*entity.Entity, build.SkillID, entity.ID) pb.ErrorCode {
	return pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED
}
func (host) Abort(*entity.Entity)              {}
func (host) Engaged(_, _ *entity.Entity)       {}
func (host) Place(e *entity.Entity, p geom.Pt) { e.Move.Place(p) }
func (host) GaveUp(*entity.Entity)             {}

// testRules are the AI parameters of the unit tests (the values
// WORLD-RUNTIME-V1 carries today).
var testRules = ai.Rules{
	Threat:    combat.ThreatParams{DecayBPS: 200, DecayInterval: 1000, SwitchBPS: 1000},
	OutOfZone: 3000, Stuck: 3000, Repath: 500, Budget: 64,
}

// RulesFrom maps the WORLD-RUNTIME-V1 keys (per-second decay) and rejects
// unusable values.
func TestRulesFrom(t *testing.T) {
	rt := bind.WorldRuntime{AggroDecayPerSec: 200, AggroHysteresis: 1000, LeashReturn: 3000, StuckDetect: 3000,
		RepathInterval: 500, AIDecisionBudget: 64}
	r, err := ai.RulesFrom(rt)
	if err != nil || r != testRules {
		t.Fatalf("rules %+v %v", r, err)
	}
	rt.AIDecisionBudget = 0
	if _, err := ai.RulesFrom(rt); err == nil {
		t.Fatal("zero budget accepted")
	}
}

func TestRulesValidate(t *testing.T) {
	if err := testRules.Validate(); err != nil {
		t.Fatal(err)
	}
	r := testRules
	r.Budget = 0
	if _, err := ai.New(r, flat{}, nil); err == nil {
		t.Fatal("zero budget accepted")
	}
}

// With a budget of 2 decisions a tick, four monsters that each see a
// player are pulled two per tick, round robin.
func TestDecisionBudget(t *testing.T) {
	r := testRules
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
			Mob: entity.Mob{Aggro: 8000, Leash: 20_000, Skills: []build.SkillID{"n01_bite"}}, Move: move.NewMover(at, 0, 0)})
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
