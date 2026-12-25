package ai_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Skill rotation (总指挥 2026-12-25, ISS-316): a monster casts every skill
// of its template, choosing from configuration only — each skill's own
// cooldown and range, its ai_priority and ai_weight, and its boss phase.

// rotSkill is one skill of the rotation host: what the AI reads (info) and
// what the cast machine would record on a cast (its cooldown).
type rotSkill struct {
	info     ai.SkillInfo
	cooldown num.Millis
}

// rotCast is one started cast.
type rotCast struct {
	at    num.Millis
	skill build.SkillID
}

// rotHost stands in for the scene's cast machine: a cast starts when the
// monster's attack interval has passed and the skill is off cooldown, and
// records both as absolute times like cast.Machine does.
type rotHost struct {
	host
	skills   map[build.SkillID]rotSkill
	interval num.Millis
	now      *num.Millis
	casts    *[]rotCast
}

func (h rotHost) SkillInfo(id build.SkillID) (ai.SkillInfo, bool) {
	s, ok := h.skills[id]
	return s.info, ok
}

func (h rotHost) Cast(e *entity.Entity, id build.SkillID, _ entity.ID) bool {
	now := *h.now
	s, ok := h.skills[id]
	if !ok || now < e.BasicReady {
		return false
	}
	if cd, ok := e.Combat.CooldownOf(string(id)); ok && now < cd.ReadyAt {
		return false
	}
	e.BasicReady = now + h.interval
	if s.cooldown > 0 {
		e.Combat.SetCooldown(entity.Cooldown{Skill: string(id), ReadyAt: now + s.cooldown, Total: s.cooldown})
	}
	if h.casts != nil {
		*h.casts = append(*h.casts, rotCast{now, id})
	}
	return true
}

type rotRig struct {
	br    *ai.Brain
	h     rotHost
	mob   *entity.Entity
	pl    *entity.Entity
	now   num.Millis
	casts []rotCast
}

// newRotRig puts a player at distance from a monster that casts skills
// (in template order) and stands still (move speed 0) unless speed is set.
func newRotRig(t *testing.T, r ai.Rules, skills map[build.SkillID]rotSkill, order []build.SkillID, distance int64) *rotRig {
	t.Helper()
	br, err := ai.New(r, flat{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	g := &rotRig{br: br}
	g.h = rotHost{host: host{ents: entity.NewTable()}, skills: skills, interval: 1800, now: &g.now, casts: &g.casts}
	at := geom.Pt{X: 50_000, Y: 50_000}
	if g.pl, err = g.h.ents.Add(entity.Entity{Kind: entity.Player, Character: port.CharacterID(1), Alive: true,
		Move: move.NewMover(geom.Pt{X: at.X + distance, Y: at.Y}, 0, 0)}); err != nil {
		t.Fatal(err)
	}
	if g.mob, err = g.h.ents.Add(entity.Entity{Kind: entity.Monster, Alive: true, Home: entity.Home{Pos: at, ReturnRadius: 1 << 30},
		Mob: entity.Mob{Aggro: 12_000, Leash: 1 << 30, Skills: order}, Move: move.NewMover(at, 0, 0)}); err != nil {
		t.Fatal(err)
	}
	setStat(g.mob, attr.StatHPMax, 100_000)
	g.mob.Combat.HP = 100_000
	return g
}

func setStat(e *entity.Entity, id attr.StatID, v int64) {
	i, _ := id.Index()
	e.Stats.Values[i] = v
}

// run steps 50 ms ticks until the rig's clock reaches until.
func (g *rotRig) run(until num.Millis) {
	for g.now < until {
		g.now += 50
		g.mob.Move.Step(g.now, g.mob.Speed(), flat{}, g.mob.Lock())
		g.br.Step(g.h, g.now)
	}
}

func (g *rotRig) castsOf(id build.SkillID) []num.Millis {
	var at []num.Millis
	for _, c := range g.casts {
		if c.skill == id {
			at = append(at, c.at)
		}
	}
	return at
}

// eliteSkills is an elite's pair: the rank attack (N01, priority 0, no
// cooldown of its own) and the signature smash (E01, priority 1, 8 s).
func eliteSkills() (map[build.SkillID]rotSkill, []build.SkillID) {
	return map[build.SkillID]rotSkill{
		"basic": {info: ai.SkillInfo{Range: 2000, Weight: 1}},
		"smash": {info: ai.SkillInfo{Range: 4000, Priority: 1, Weight: 1}, cooldown: 8000},
	}, []build.SkillID{"basic", "smash"}
}

// (a) A template with two skills casts both within 20 s, not only the
// first of skill_ids.
func TestRotationCastsEverySkill(t *testing.T) {
	skills, order := eliteSkills()
	g := newRotRig(t, testRules, skills, order, 1500)
	g.run(20_000)
	if len(g.castsOf("basic")) == 0 || len(g.castsOf("smash")) == 0 {
		t.Fatalf("casts %+v: want both basic and smash", g.casts)
	}
}

// (b) During a skill's cooldown that skill is not cast again; the rank
// attack fills the gap.
func TestRotationRespectsCooldown(t *testing.T) {
	skills, order := eliteSkills()
	g := newRotRig(t, testRules, skills, order, 1500)
	g.run(30_000)
	smash := g.castsOf("smash")
	if len(smash) < 2 {
		t.Fatalf("smash cast %d times in 30 s, want at least 2 (8 s cooldown)", len(smash))
	}
	for i := 1; i < len(smash); i++ {
		if d := smash[i] - smash[i-1]; d < skills["smash"].cooldown {
			t.Fatalf("smash cast %d ms after the previous one, cooldown %d", d, skills["smash"].cooldown)
		}
	}
	for _, at := range g.castsOf("basic") {
		if at < smash[0] || at > smash[1] {
			continue
		}
		return // a basic attack inside the cooldown window
	}
	t.Fatalf("no basic attack between smashes at %d and %d: %+v", smash[0], smash[1], g.casts)
}

// The first cast of a ready signature skill wins over the rank attack:
// higher ai_priority first.
func TestRotationPrefersHigherPriority(t *testing.T) {
	skills, order := eliteSkills()
	g := newRotRig(t, testRules, skills, order, 1500)
	g.run(500)
	if len(g.casts) == 0 || g.casts[0].skill != "smash" {
		t.Fatalf("casts %+v: want smash first", g.casts)
	}
}

// (c) A skill out of range is not chosen while another one in range is
// ready: the monster does not walk in for its preferred melee skill.
func TestRotationSkipsOutOfRangeSkill(t *testing.T) {
	skills := map[build.SkillID]rotSkill{
		"melee": {info: ai.SkillInfo{Range: 2000, Priority: 1, Weight: 1}, cooldown: 5000},
		"bolt":  {info: ai.SkillInfo{Range: 6000, Weight: 1}},
	}
	g := newRotRig(t, testRules, skills, []build.SkillID{"melee", "bolt"}, 4000)
	setStat(g.mob, attr.StatMoveSpeed, 3000)
	g.run(10_000)
	if len(g.casts) == 0 || g.casts[0].skill != "bolt" || g.casts[0].at > 100 {
		t.Fatalf("casts %+v: want bolt at once", g.casts)
	}
	if n := len(g.castsOf("melee")); n != 0 {
		t.Fatalf("melee cast %d times from 4 m (range 2 m)", n)
	}
}

// Nothing in range: the monster walks towards its preferred ready skill's
// range and casts it there.
func TestRotationApproachesPreferredSkill(t *testing.T) {
	skills, order := eliteSkills()
	g := newRotRig(t, testRules, skills, order, 7000)
	setStat(g.mob, attr.StatMoveSpeed, 3000)
	for g.now < 3000 && len(g.casts) == 0 {
		g.run(g.now + 50)
	}
	if len(g.casts) == 0 || g.casts[0].skill != "smash" {
		t.Fatalf("casts %+v: want smash once in its 4 m range", g.casts)
	}
	if d := geom.Dist2(g.mob.Move.Pos(), g.pl.Move.Pos()); d > 4000*4000 || d <= 2000*2000 {
		t.Fatalf("monster cast from %d mm² off the player, want within 4 m and beyond 2 m", d)
	}
}

// Boss phases (02_requirements/10 §5): a skill tagged for phase 2 is not
// cast above the first HP threshold and is cast once HP fell below it;
// the phase does not drop back when HP rises again.
func TestRotationBossPhaseGate(t *testing.T) {
	skills := map[build.SkillID]rotSkill{
		"basic":  {info: ai.SkillInfo{Range: 2000, Weight: 1}},
		"first":  {info: ai.SkillInfo{Range: 4000, Priority: 1, Weight: 1, Phase: 1}, cooldown: 9000},
		"second": {info: ai.SkillInfo{Range: 4000, Priority: 1, Weight: 1, Phase: 2}, cooldown: 9000},
	}
	r := testRules
	r.Phases = [ai.MaxPhaseThresholds]num.BPS{7000, 3500}
	g := newRotRig(t, r, skills, []build.SkillID{"basic", "first", "second"}, 1500)
	g.run(10_000)
	if len(g.castsOf("second")) != 0 || len(g.castsOf("first")) == 0 {
		t.Fatalf("full HP casts %+v: want phase 1 only", g.casts)
	}
	g.mob.Combat.HP = 69_000
	g.run(30_000)
	g.mob.Combat.HP = 100_000 // healed: no return to phase 1 (10 §5)
	from := len(g.casts)
	g.run(60_000)
	if len(g.castsOf("second")) == 0 {
		t.Fatalf("casts %+v: phase 2 skill never cast below 70%%", g.casts)
	}
	for _, c := range g.casts[from:] {
		if c.skill == "first" {
			t.Fatalf("phase 1 skill cast at %d after phase 2 began", c.at)
		}
	}
}

// Equal priorities are broken by ai_weight with a seeded draw: both skills
// are cast, and the same run casts the same sequence.
func TestRotationWeightedTieIsDeterministic(t *testing.T) {
	run := func() []rotCast {
		skills := map[build.SkillID]rotSkill{
			"left":  {info: ai.SkillInfo{Range: 2000, Weight: 1}},
			"right": {info: ai.SkillInfo{Range: 2000, Weight: 3}},
		}
		g := newRotRig(t, testRules, skills, []build.SkillID{"left", "right"}, 1500)
		g.run(60_000)
		return g.casts
	}
	a, b := run(), run()
	if !slices.Equal(a, b) {
		t.Fatalf("two runs differ:\n%v\n%v", a, b)
	}
	var left, right int
	for _, c := range a {
		if c.skill == "left" {
			left++
		} else {
			right++
		}
	}
	if left == 0 || right <= left {
		t.Fatalf("left %d, right %d casts: want both, right (weight 3) more often", left, right)
	}
}
