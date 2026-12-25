package ai_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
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
	// refuse makes the cast machine refuse a skill with that code; calls
	// counts the submissions.
	refuse map[build.SkillID]pb.ErrorCode
	calls  *int
}

func (h rotHost) SkillInfo(id build.SkillID) (ai.SkillInfo, bool) {
	s, ok := h.skills[id]
	return s.info, ok
}

func (h rotHost) Cast(e *entity.Entity, id build.SkillID, _ entity.ID) pb.ErrorCode {
	now := *h.now
	if h.calls != nil {
		*h.calls++
	}
	s, ok := h.skills[id]
	switch {
	case !ok:
		return pb.ErrorCode_ERROR_CODE_SKILL_UNKNOWN
	case e.Action != entity.ActionFree:
		return pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED
	case h.refuse[id] != 0:
		return h.refuse[id]
	case now < e.BasicReady:
		return pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN
	}
	if cd, ok := e.Combat.CooldownOf(string(id)); ok && now < cd.ReadyAt {
		return pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN
	}
	e.BasicReady = now + h.interval
	if s.cooldown > 0 {
		e.Combat.SetCooldown(entity.Cooldown{Skill: string(id), ReadyAt: now + s.cooldown, Total: s.cooldown})
	}
	if h.casts != nil {
		*h.casts = append(*h.casts, rotCast{now, id})
	}
	return 0
}

type rotRig struct {
	br    *ai.Brain
	h     rotHost
	mob   *entity.Entity
	pl    *entity.Entity
	now   num.Millis
	casts []rotCast
	calls int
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
	g.h = rotHost{host: host{ents: entity.NewTable()}, skills: skills, interval: 1800, now: &g.now, casts: &g.casts, calls: &g.calls}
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

// 10 §5: the host hears each boss phase entered once and in order — one
// hit from 100% to 30% enters phase 2 then phase 3; healed back up and
// hurt again it hears nothing; after a leash reset (a new fight) the
// phases are entered anew.
func TestPhaseEnteredOncePerThreshold(t *testing.T) {
	skills := map[build.SkillID]rotSkill{"basic": {info: ai.SkillInfo{Range: 2000, Weight: 1}}}
	r := testRules
	r.Phases = [ai.MaxPhaseThresholds]num.BPS{7000, 3500}
	g := newRotRig(t, r, skills, []build.SkillID{"basic"}, 1500)
	var got []phaseEntry
	g.h.entered = &got
	g.run(1000)
	g.mob.Combat.HP = 30_000
	g.br.Hit(g.h, g.mob, g.pl, 70_000, g.now)
	want := []phaseEntry{{2, 3, 7000}, {3, 3, 3500}}
	if !slices.Equal(got, want) {
		t.Fatalf("phases entered %+v, want %+v", got, want)
	}
	g.mob.Combat.HP = 100_000
	g.run(2000)
	g.mob.Combat.HP = 20_000
	g.br.Hit(g.h, g.mob, g.pl, 80_000, g.now)
	g.run(3000)
	if len(got) != 2 {
		t.Fatalf("phases re-entered after healing: %+v", got[2:])
	}
	g.mob.Mob.Phase = 0 // what a leash reset does (goHome)
	g.mob.Combat.HP = 69_000
	g.br.Hit(g.h, g.mob, g.pl, 1, g.now)
	if len(got) != 3 || got[2].phase != 2 {
		t.Fatalf("phases after a leash reset %+v", got)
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

// tiedSkills are two equal-priority skills in reach: every pick draws.
func tiedSkills() (map[build.SkillID]rotSkill, []build.SkillID) {
	return map[build.SkillID]rotSkill{
		"left":  {info: ai.SkillInfo{Range: 2000, Weight: 1}},
		"right": {info: ai.SkillInfo{Range: 2000, Weight: 3}},
	}, []build.SkillID{"left", "right"}
}

// A stunned monster (action locked by a control state) makes no draw and
// submits nothing until the control ends, so its later picks do not
// depend on how long the control lasted (review M2).
func TestRotationNoDrawWhileActionLocked(t *testing.T) {
	skills, order := tiedSkills()
	g := newRotRig(t, testRules, skills, order, 1500)
	g.mob.Action = entity.ActionLocked
	g.run(5000)
	if g.mob.Mob.Draws != 0 || g.calls != 0 {
		t.Fatalf("stunned monster made %d draws and %d submissions", g.mob.Mob.Draws, g.calls)
	}
	g.mob.Action = entity.ActionFree
	g.run(5100)
	if len(g.casts) != 1 {
		t.Fatalf("casts %+v after the control ended, want one", g.casts)
	}
}

// A refusal that is not about the skill (here the target) ends the
// attempt: no fallback to the other skills, one submission per draw
// (review M2).
func TestRotationStopsOnTargetRefusal(t *testing.T) {
	skills, order := tiedSkills()
	g := newRotRig(t, testRules, skills, order, 1500)
	g.h.refuse = map[build.SkillID]pb.ErrorCode{
		"left": pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET, "right": pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET}
	g.run(1000)
	if g.calls == 0 || uint64(g.calls) != g.mob.Mob.Draws {
		t.Fatalf("%d submissions, %d draws: want one submission per draw, no fallback", g.calls, g.mob.Mob.Draws)
	}
}

// A refusal about the skill itself falls back to the next best skill.
func TestRotationFallsBackOnSkillRefusal(t *testing.T) {
	skills, order := eliteSkills()
	g := newRotRig(t, testRules, skills, order, 1500)
	g.h.refuse = map[build.SkillID]pb.ErrorCode{"smash": pb.ErrorCode_ERROR_CODE_SKILL_CONDITION_UNMET}
	g.run(100)
	if len(g.casts) != 1 || g.casts[0].skill != "basic" {
		t.Fatalf("casts %+v: want basic after smash was refused", g.casts)
	}
}

// A skill with unlimited reach (self, no range, no area: W01's phantoms)
// does not pin the monster in place: a phase-2 boss still chases a target
// 12 m away, casting the phantoms on the way (review M4).
func TestRotationUnlimitedReachKeepsChasing(t *testing.T) {
	skills := map[build.SkillID]rotSkill{
		"basic":   {info: ai.SkillInfo{Range: 2000, Weight: 1}},
		"phantom": {info: ai.SkillInfo{Priority: 1, Weight: 1, Phase: 2}, cooldown: 18_000},
	}
	r := testRules
	r.Phases = [ai.MaxPhaseThresholds]num.BPS{7000, 3500}
	g := newRotRig(t, r, skills, []build.SkillID{"basic", "phantom"}, 12_000)
	g.mob.Mob.Aggro = 20_000
	g.mob.Combat.HP = 60_000
	g.mob.BasicReady = 2000 // the rank interval runs: the phantoms wait, the chase must not
	setStat(g.mob, attr.StatMoveSpeed, 3000)
	g.run(3000)
	if d := geom.Dist2(g.mob.Move.Pos(), g.pl.Move.Pos()); d > 8000*8000 {
		t.Fatalf("boss still %d mm² from the player after 3 s, want it to have closed in", d)
	}
	if len(g.castsOf("phantom")) != 1 {
		t.Fatalf("casts %+v: want the phantoms cast once on the way", g.casts)
	}
}

// phaseSource is a configuration with one MONSTER-MONSTER-TEMPLATES-V1
// boss_phase.enter_hp_bps value.
type phaseSource struct{ v any }

func (phaseSource) Hash() string                       { return "" }
func (phaseSource) Tables() []string                   { return nil }
func (phaseSource) ActiveRows(string) []map[string]any { return nil }
func (s phaseSource) ParamSet(id string) (gamedata.ParamSet, bool) {
	if id != "MONSTER-MONSTER-TEMPLATES-V1" {
		return gamedata.ParamSet{}, false
	}
	return gamedata.ParamSet{ID: id, Params: map[string]gamedata.Param{"boss_phase.enter_hp_bps": {Type: "_bps", Value: s.v}}}, true
}

// PhasesFrom reads the thresholds and rejects a malformed value instead of
// ignoring it (review M3).
func TestPhasesFrom(t *testing.T) {
	got, err := ai.PhasesFrom(phaseSource{[]any{int64(7000), int64(3500)}})
	if err != nil || got != [ai.MaxPhaseThresholds]num.BPS{7000, 3500} {
		t.Fatalf("phases %v (%v)", got, err)
	}
	for _, bad := range []any{int64(7000), "7000", []any{"x"}, map[string]any{}} {
		if _, err := ai.PhasesFrom(phaseSource{bad}); !errors.Is(err, ai.ErrInvalidRules) {
			t.Errorf("value %#v: error %v, want ErrInvalidRules", bad, err)
		}
	}
	r := testRules
	r.Phases = [ai.MaxPhaseThresholds]num.BPS{3500, 7000}
	if err := r.Validate(); err == nil {
		t.Error("ascending thresholds accepted")
	}
}

// A leash reset puts a phased boss back to phase 1 and says so: the host
// hears phase 1 (threshold 0) once, so viewers drop the last phase shown.
func TestLeashResetAnnouncesPhaseOne(t *testing.T) {
	skills := map[build.SkillID]rotSkill{"basic": {info: ai.SkillInfo{Range: 2000, Weight: 1}}}
	r := testRules
	r.Phases = [ai.MaxPhaseThresholds]num.BPS{7000, 3500}
	g := newRotRig(t, r, skills, []build.SkillID{"basic"}, 1500)
	var got []phaseEntry
	g.h.entered = &got
	g.run(1000)
	g.mob.Combat.HP = 60_000
	g.br.Hit(g.h, g.mob, g.pl, 40_000, g.now)
	g.pl.Alive = false // the only fighter is gone: the boss gives up
	g.run(4000)
	if g.mob.Mob.State != entity.MobReturn && g.mob.Mob.Phase != 0 {
		t.Fatalf("state %v phase %d, want the boss reset", g.mob.Mob.State, g.mob.Mob.Phase)
	}
	want := []phaseEntry{{2, 3, 7000}, {1, 3, 0}}
	if !slices.Equal(got, want) {
		t.Fatalf("phases %+v, want %+v", got, want)
	}
}
