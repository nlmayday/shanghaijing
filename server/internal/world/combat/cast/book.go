// Package cast is the data-driven skill cast state machine shared by
// players and monsters (P1-A09; architecture §7): validation, windup,
// commit (resource and cooldown), recovery, cancel and interrupt. It reads
// the same skill contracts and sect mechanics as the timeline kernel
// (bind.TimelineKit: ManualKit.Skills, timeline.Mechanics) and steps casts
// with rules/skill; nothing here branches on a skill ID. Every method runs
// on the map loop.
package cast

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// CancelRule is a skill's cancel_rule (02_requirements/04 §11).
type CancelRule uint8

// Cancel rules. DEFAULT and BEFORE_COMMIT let the caster cancel during the
// windup (nothing is spent before the commit point); NONE never.
const (
	CancelBeforeCommit CancelRule = iota + 1
	CancelNever
)

func cancelRuleOf(v string) (CancelRule, error) {
	switch v {
	case "DEFAULT", "BEFORE_COMMIT":
		return CancelBeforeCommit, nil
	case "NONE":
		return CancelNever, nil
	}
	return 0, fmt.Errorf("cast: unknown cancel_rule %q", v)
}

// Entry is one skill as the runtime casts it.
type Entry struct {
	// Contract is the timeline contract of the skill (bind.TimelineKit:
	// for a class basic attack, Cooldown is the class base interval).
	Contract skill.Contract
	Basic    bool
	Cancel   CancelRule
	// Telegraph is the warning cue key (telegraph_asset, DEC-2026-114).
	Telegraph string
	// SelfRadius is the radius of the ring a monster caster shows around itself
	// when the skill has no hit shape (NONE) and a windup; 0 for every other skill,
	// player and soul skills included (telegraph.self_radius_m).
	SelfRadius num.Millimetres
	// Display is the skill's SkillDisplay (shared, read only).
	Display *pb.SkillDisplay
	// ProjectileSpeed is projectile_speed_mm_per_s of a PROJECTILE skill:
	// its hits land after the flight (P1-A14); 0 lands at the commit.
	ProjectileSpeed int64
	// Behavior is skills.behavior_id: the registry key of its behaviour
	// module, empty for the generic behaviour (P1-A17).
	Behavior string
	// Movement is skills.movement_rule (DASH, DASH_TO_TARGET, ...).
	Movement string
	// Recast is the second-stage window of a two-stage skill (the
	// duration_ms of its return point effect; P2-F04), 0 for one stage.
	Recast num.Millis
	// Effects are its apply_effect_ids in configuration order.
	Effects []string
	// Heavy: the row carries HeavyTag; its hits are heavy (P1-S07).
	Heavy bool
	// HeavyCast: the row carries any of gamedata.HeavyTags; CastStarted.heavy.
	HeavyCast bool
	// Anim is skills.anim: the monster sprite atlas action the client plays
	// for the cast (CastStarted.anim), empty for its default attack.
	Anim string
	// InterruptGuard is skills.interrupt_guard_next_cast: once a windup of
	// the skill is interrupted, its next windup takes no interrupt (ISS-337,
	// 总指挥 2026-12-26: interrupts do not chain on the same skill).
	InterruptGuard bool
	// HitCoefficient and HitFlat are the row's own per-hit direct damage
	// terms (coefficient_fp, flat_value) before the timeline contract folds
	// field ticks and repeated strikes in: the single hit of the tooltip
	// forecast (SkillDisplay.damage_min/max).
	HitCoefficient num.RatioFP
	HitFlat        int64
	// AI is how the monster AI chooses the skill (ISS-316).
	AI AIChoice
}

// WarnedHeavy reports whether the skill is a heavy skill with a warning:
// a heavy tag (gamedata.HeavyTags) and a telegraph_asset (ISS-223: the
// skills whose windup starts the elite-warning tutorial).
func (e *Entry) WarnedHeavy() bool { return e.HeavyCast && e.Telegraph != "" }

// AIChoice is a monster skill's selection inputs: skills.ai_priority
// (default 0), skills.ai_weight (default 1) and the boss phase of an
// ai_tags boss_phase.N tag (0: every phase; 02_requirements/10 §5).
type AIChoice struct {
	Priority int64
	Weight   uint64
	Phase    uint8
}

// Defaults of the optional AI fields (skills.schema ai_priority, ai_weight).
const (
	defaultAIPriority = 0
	defaultAIWeight   = 1
)

// maxAIWeight bounds ai_weight so that the weights of up to 64 skills
// never overflow the draw's uint64 sum (rng.WeightedPick): a bound of the
// arithmetic, not a gameplay number.
const maxAIWeight = 1 << 32

// bossPhaseTag is the ai_tags prefix naming a skill's boss phase.
const bossPhaseTag = "boss_phase."

// aiChoiceOf reads a row's AIChoice.
func aiChoiceOf(row map[string]any) (AIChoice, error) {
	c := AIChoice{Priority: defaultAIPriority, Weight: defaultAIWeight}
	if v, ok := row["ai_priority"].(int64); ok {
		c.Priority = v
	}
	if v, ok := row["ai_weight"].(int64); ok {
		if v < 1 || v > maxAIWeight {
			return c, fmt.Errorf("ai_weight %d outside 1–%d", v, int64(maxAIWeight))
		}
		c.Weight = uint64(v)
	}
	tags, _ := row["ai_tags"].([]any)
	for _, t := range tags {
		s, _ := t.(string)
		n, ok := strings.CutPrefix(s, bossPhaseTag)
		if !ok {
			continue
		}
		p, err := strconv.ParseUint(n, 10, 8)
		if err != nil || p == 0 {
			return c, fmt.Errorf("ai_tags %q: phase must be 1–255", s)
		}
		if c.Phase != 0 {
			return c, fmt.Errorf("ai_tags: two boss phases %d and %d", c.Phase, p)
		}
		c.Phase = uint8(p)
	}
	return c, nil
}

// Book is the skill table of a map: entries by skill ID and the sect
// mechanics by manual and realm.
type Book struct {
	entries map[build.SkillID]*Entry
	effects map[string]*EffectDef
	basics  map[build.ClassID]build.SkillID
	skill   skill.Params
	combat  combat.Params
	realm   realm.Params
	kit     bind.TimelineKit
	// passives are the manual node effects by manual and realm index.
	passives map[build.ManualID][][]string
	// runtime is WORLD-RUNTIME-V1 (body radii of displacement landings).
	runtime bind.WorldRuntime
	// manuals are each class's ManualDisplay list and slotNodes the class
	// active slots' unlock nodes (P2-A09b), shared by every skill view.
	manuals   map[build.ClassID][]*pb.ManualDisplay
	slotNodes []uint32
	// triggers is the derived trigger source table by effect ID (P2-A05).
	triggers []TriggerSource
	// threat is each class's skill hit threat factor (P2-A06).
	threat map[string]num.RatioFP
}

// NewBook builds the book from the configuration: b must have bound attr,
// combat, skill and realm, kit is bind.Timeline of the same source.
func NewBook(src bind.Source, b bind.Bundle, kit bind.TimelineKit) (*Book, error) {
	for _, p := range []bind.Package{bind.Combat, bind.Skill, bind.Realm} {
		if err := b.Err(p); err != nil {
			return nil, fmt.Errorf("cast: book: %w", err)
		}
	}
	bk := &Book{entries: map[build.SkillID]*Entry{}, basics: map[build.ClassID]build.SkillID{},
		skill: b.Skill.Params, combat: b.Combat.Params, realm: b.Realm.Params, kit: kit}
	contracts := map[build.SkillID]skill.Contract{}
	bound := map[build.SkillID]skill.Contract{}
	for _, c := range b.Skill.Params.Skills {
		contracts[c.SkillID] = kit.Contract(c)
		bound[c.SkillID] = c
	}
	for _, mk := range kit.Manuals {
		for id, c := range mk.Skills {
			contracts[id] = c
		}
		bk.basics[mk.Class] = mk.Basic.SkillID
	}
	rows := map[string]map[string]any{}
	for _, r := range src.ActiveRows("skill/skills") {
		rows[str(r["id"])] = r
	}
	effects := map[string]map[string]any{}
	for _, r := range src.ActiveRows("skill/effects") {
		effects[str(r["id"])] = r
	}
	bk.effects = effectDefs(effects)
	if err := registeredStatuses(bk.effects, bk.combat); err != nil {
		return nil, err
	}
	var err error
	if bk.triggers, err = registerTriggers(bk.effects, bk.combat.Triggers); err != nil {
		return nil, err
	}
	if bk.passives, err = passiveNodes(src, kit.Realms, bk.effects); err != nil {
		return nil, err
	}
	if bk.manuals, err = manualDisplays(src, effects); err != nil {
		return nil, err
	}
	bk.slotNodes = slotNodes(bk.skill.SlotUnlockNodes)
	if bk.threat, err = classThreatFactors(src); err != nil {
		return nil, err
	}
	if bk.runtime, err = bind.BindWorldRuntime(src); err != nil {
		return nil, fmt.Errorf("cast: book: %w", err)
	}
	for id, c := range contracts {
		row, ok := rows[string(id)]
		if !ok {
			return nil, fmt.Errorf("cast: book: skill %s has no skill/skills row", id)
		}
		e, err := entryOf(c, row)
		if err != nil {
			return nil, fmt.Errorf("cast: book: %s: %w", id, err)
		}
		if str(row["monster_owner"]) != "" {
			e.SelfRadius = bk.skill.TelegraphSelfRadius
		}
		e.Basic = c.Route == skill.RouteBasic
		if e.Basic {
			// The basic attack's button shows its interval at no attack
			// speed (P1-S07); CooldownSync carries each actual one.
			e.Display.CooldownMs = uint32(skill.BasicInterval(bk.skill, c.Cooldown, 0, 0))
		}
		e.HitCoefficient, e.HitFlat = c.Coefficient, c.FlatValue
		if raw, ok := bound[id]; ok {
			e.HitCoefficient, e.HitFlat = raw.Coefficient, raw.FlatValue
		}
		e.ProjectileSpeed = projectileSpeed(c.Collision, row)
		e.Behavior, e.Movement, e.Effects = str(row["behavior_id"]), str(row["movement_rule"]), appliedEffects(row)
		for _, ef := range e.Effects {
			if _, ok := bk.effects[ef]; !ok {
				return nil, fmt.Errorf("cast: book: %s applies unknown effect %s", id, ef)
			}
		}
		perStrikeCoefficient(e, bk.effects) // P2-F04, ISS-374
		e.Recast = recastWindow(e, bk.effects)
		e.Display.Recast = recastOf(e) // P2-C12
		bk.entries[id] = e
	}
	return bk, nil
}

func entryOf(c skill.Contract, row map[string]any) (*Entry, error) {
	cancel, err := cancelRuleOf(str(row["cancel_rule"]))
	if err != nil {
		return nil, err
	}
	d, err := displayOf(c, row)
	if err != nil {
		return nil, err
	}
	ai, err := aiChoiceOf(row)
	if err != nil {
		return nil, err
	}
	return &Entry{Contract: c, Cancel: cancel, Telegraph: str(row["telegraph_asset"]), Display: d, Heavy: hasTag(row, HeavyTag), HeavyCast: hasAnyTag(row, gamedata.HeavyTags),
		InterruptGuard: row["interrupt_guard_next_cast"] == true, AI: ai, Anim: str(row["anim"])}, nil
}

// HeavyTag is the skill row tag that makes its hits heavy (DamageDealt
// hit_weight, P1-S07).
const HeavyTag = gamedata.HitHeavyTag

func hasAnyTag(row map[string]any, tags []string) bool {
	for _, t := range tags {
		if hasTag(row, t) {
			return true
		}
	}
	return false
}

func hasTag(row map[string]any, tag string) bool {
	tags, _ := row["tags"].([]any)
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

// Entry returns the skill's entry.
func (b *Book) Entry(id build.SkillID) (*Entry, bool) {
	e, ok := b.entries[id]
	return e, ok
}

// Effect returns an effects row.
func (b *Book) Effect(id string) (*EffectDef, bool) {
	e, ok := b.effects[id]
	return e, ok
}

// Realm is the realm parameters.
func (b *Book) Realm() realm.Params { return b.realm }

// Basic is the class's basic attack.
func (b *Book) Basic(c build.ClassID) build.SkillID { return b.basics[c] }

// Skill is the skill parameters.
func (b *Book) Skill() skill.Params { return b.skill }

// Combat is the combat parameters.
func (b *Book) Combat() combat.Params { return b.combat }

// Mechanics are the sect mechanics of a manual at a node (the same
// timeline.Mechanics the timeline kernel reads); empty when the manual or
// node has none (monsters).
func (b *Book) Mechanics(m build.ManualID, node build.Node) timeline.Mechanics {
	a, err := realm.Anchors(b.realm, node)
	if err != nil {
		return timeline.Mechanics{}
	}
	mech, err := b.kit.MechanicsAt(m, a.Realm)
	if err != nil {
		return timeline.Mechanics{}
	}
	return mech
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// registeredStatuses refuses effects rows naming a status the status
// dictionary does not register (02_requirements/05 §7.0.1: an
// unregistered status never enters the formal configuration).
func registeredStatuses(effects map[string]*EffectDef, p combat.Params) error {
	for _, id := range slices.Sorted(maps.Keys(effects)) {
		st := effects[id].Status
		if st == "" {
			continue
		}
		if _, err := combat.LookupStatus(p, st); err != nil {
			return fmt.Errorf("cast: book: effect %s: %w", id, err)
		}
	}
	return nil
}
