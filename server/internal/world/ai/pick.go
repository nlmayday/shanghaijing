package ai

import (
	"fmt"
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// Skill rotation (总指挥 2026-12-25; the design gives no selection rule,
// ISS-316). A monster chooses among its template's skill_ids from
// configuration only:
//
//   - a skill is a candidate when its boss phase (ai_tags boss_phase.N) is
//     the monster's current phase or it has none, and its own cooldown
//     (the absolute ReadyAt the cast machine recorded) has passed;
//   - among the candidates within reach of the target, the highest
//     ai_priority wins; equal priorities are drawn by ai_weight from a
//     seeded RNG_COMBAT stream;
//   - with no candidate within reach, the monster walks towards the reach
//     of its best candidate (highest priority, then the longest reach).
//
// The rank attack interval (10 §2, ISS-148) still gates every cast.

// SkillInfo is what the AI reads of a monster skill.
type SkillInfo struct {
	// Range is how far the target may be: range_m, or the area radius of
	// a self-centred skill without range_m; 0 = not limited.
	Range num.Millimetres
	// Priority is ai_priority (default 0): higher is chosen first.
	Priority int64
	// Weight is ai_weight (default 1): the draw weight among equal
	// priorities.
	Weight uint64
	// Phase is the boss phase of an ai_tags boss_phase.N skill; 0 = every
	// phase.
	Phase uint8
	// Sight: the cast machine refuses the skill while a map blocker cuts
	// the line from the monster to its target (cast.MonsterSight: a ranged
	// skill with line_of_sight; 总指挥 2026-12-27, ISS-358). Such a skill
	// is not within reach behind a wall.
	Sight bool
}

// MaxPhaseThresholds bounds the boss phase HP thresholds.
const MaxPhaseThresholds = 4

// maxPickSkills is the most skills a cast attempt walks (the tried skills
// are one 64-bit mask).
const maxPickSkills = 64

// drawTag is the use tag of the AI's skill draw stream.
const drawTag = "ai.skill"

// bpsOne is 100% in basis points (a unit, not a tunable).
const bpsOne = 10000

// Param set and key of the boss phase thresholds (02_requirements/10 §5).
const (
	monsterParams = "MONSTER-MONSTER-TEMPLATES-V1"
	phaseKey      = "boss_phase.enter_hp_bps"
)

// RulesFromSource is RulesFrom with the boss phase thresholds of src.
func RulesFromSource(src bind.Source, rt bind.WorldRuntime) (Rules, error) {
	r, err := RulesFrom(rt)
	if err != nil {
		return r, err
	}
	if r.Phases, err = PhasesFrom(src); err != nil {
		return r, err
	}
	return r, r.Validate()
}

// PhasesFrom reads the boss phase HP thresholds (10 §5: 70% and 35%) from
// MONSTER-MONSTER-TEMPLATES-V1; none configured = a single phase.
func PhasesFrom(src bind.Source) ([MaxPhaseThresholds]num.BPS, error) {
	var out [MaxPhaseThresholds]num.BPS
	ps, ok := src.ParamSet(monsterParams)
	if !ok {
		return out, nil
	}
	p, ok := ps.Params[phaseKey]
	if !ok {
		return out, nil
	}
	vs, ok := p.Value.([]any)
	if !ok {
		return out, fmt.Errorf("%w: %s is %T, want a list of basis points", ErrInvalidRules, phaseKey, p.Value)
	}
	if len(vs) > MaxPhaseThresholds {
		return out, fmt.Errorf("%w: %s has %d thresholds, at most %d", ErrInvalidRules, phaseKey, len(vs), MaxPhaseThresholds)
	}
	for i, v := range vs {
		n, ok := intValue(v)
		if !ok {
			return out, fmt.Errorf("%w: %s[%d] = %v", ErrInvalidRules, phaseKey, i, v)
		}
		out[i] = num.BPS(n)
	}
	return out, nil
}

func intValue(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case uint64:
		return int64(n), n <= math.MaxInt64
	}
	return 0, false
}

// validPhases: thresholds strictly descending in (0, 100%), zeros only at
// the end.
func validPhases(p [MaxPhaseThresholds]num.BPS) bool {
	prev := num.BPS(bpsOne)
	end := false
	for _, t := range p {
		switch {
		case t == 0:
			end = true
		case end || t < 0 || t >= prev:
			return false
		default:
			prev = t
		}
	}
	return true
}

// phase updates and returns the monster's boss phase: one plus the
// thresholds its HP is at or below, never lower than before this fight.
// Every phase entered is reported to the host once, in order (10 §5:
// each threshold once, healing back up does not repeat it).
func (b *Brain) phase(h Host, e *entity.Entity) uint8 {
	p, count := uint8(1), uint8(1)
	hpMax, _ := e.Stats.Get(attr.StatHPMax)
	for _, t := range b.rules.Phases {
		if t == 0 {
			break
		}
		count++
		if hpMax > 0 && e.Combat.HP*bpsOne <= int64(t)*hpMax {
			p++
		}
	}
	prev := max(e.Mob.Phase, 1)
	e.Mob.Phase = max(e.Mob.Phase, p)
	for q := prev + 1; q <= e.Mob.Phase; q++ {
		h.PhaseEntered(e, q, count, b.rules.Phases[q-2])
	}
	return e.Mob.Phase
}

// phaseCount is the number of boss phases: one plus the configured thresholds.
func (b *Brain) phaseCount() uint8 {
	n := uint8(1)
	for _, t := range b.rules.Phases {
		if t == 0 {
			break
		}
		n++
	}
	return n
}

// offCooldown: the skill's own cooldown has passed.
func offCooldown(e *entity.Entity, id string, now num.Millis) bool {
	cd, ok := e.Combat.CooldownOf(id)
	return !ok || now >= cd.ReadyAt
}

// skillRange is the range the monster works at against a target at: the reach
// of its best candidate within reach (the target is inside it), otherwise
// of its best candidate to walk to, otherwise of its best skill of the
// phase still cooling down. Skills of unlimited reach (range 0: a self
// skill without an area) say nothing about where to stand and are left
// out; false when no skill of the phase has a reach (review M4). clear is
// whether the sight line to the target is clear: a Sight skill behind a
// wall is not within reach (ISS-358).
func (b *Brain) skillRange(h Host, e *entity.Entity, at geom.Pt, clear bool, now num.Millis) (SkillInfo, bool) {
	phase := b.phase(h, e)
	var near, far SkillInfo
	haveNear, haveFar, farReady := false, false, false
	for _, id := range e.Mob.Skills {
		in, ok := h.SkillInfo(id)
		if !ok || in.Range <= 0 || (in.Phase != 0 && in.Phase != phase) {
			continue
		}
		ready := offCooldown(e, string(id), now)
		if ready && reaches(e, at, in, clear) &&
			(!haveNear || in.Priority > near.Priority || (in.Priority == near.Priority && in.Range < near.Range)) {
			near, haveNear = in, true
		}
		if !haveFar || (ready && !farReady) || (ready == farReady && (in.Priority > far.Priority ||
			(in.Priority == far.Priority && in.Range > far.Range))) {
			far, haveFar, farReady = in, true, ready
		}
	}
	if haveNear {
		return near, true
	}
	return far, haveFar
}

// reaches: a target at at is inside the skill's range and, for a skill
// with the sight rule, the line to it is clear (clear).
func reaches(e *entity.Entity, at geom.Pt, in SkillInfo, clear bool) bool {
	return within(e.Move.Pos(), at, in.Range) && (clear || !in.Sight)
}

// skillRefusal reports a cast machine refusal about the skill itself (its
// cooldown, resource, reach, mechanic condition or ownership): another
// skill may still start. Any other code (action locked, dead, safe zone,
// invalid target, internal) is about the caster or the target and ends the
// attempt (review M2).
func skillRefusal(c pb.ErrorCode) bool {
	switch c {
	case pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN, pb.ErrorCode_ERROR_CODE_SKILL_OUT_OF_RANGE,
		pb.ErrorCode_ERROR_CODE_SKILL_CONDITION_UNMET, pb.ErrorCode_ERROR_CODE_SKILL_INSUFFICIENT_RESOURCE,
		pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED, pb.ErrorCode_ERROR_CODE_SKILL_UNKNOWN:
		return true
	}
	return false
}

// castBest starts the best candidate within reach of tgt and reports
// whether a cast started. Nothing is tried (and nothing drawn) before the
// rank attack interval has passed or while the monster is not free to act
// (a control state); a refusal about the skill tries the next best, any
// other refusal ends the attempt. clear is whether the sight line to tgt
// is clear (a Sight skill is not tried behind a wall).
func (b *Brain) castBest(h Host, e, tgt *entity.Entity, clear bool, now num.Millis) bool {
	if now < e.BasicReady || e.Action != entity.ActionFree {
		return false
	}
	phase := b.phase(h, e)
	var tried uint64
	for range min(len(e.Mob.Skills), maxPickSkills) {
		i, ok := b.pickSkill(h, e, tgt.Move.Pos(), clear, phase, tried, now)
		if !ok {
			return false
		}
		code := h.Cast(e, e.Mob.Skills[i], tgt.ID)
		if code == 0 {
			return true
		}
		if !skillRefusal(code) {
			return false
		}
		tried |= 1 << uint(i)
	}
	return false
}

// pickSkill is the index of the skill to cast among the untried candidates
// within reach: the highest priority, equal ones drawn by weight.
func (b *Brain) pickSkill(h Host, e *entity.Entity, at geom.Pt, clear bool, phase uint8, tried uint64, now num.Millis) (int, bool) {
	b.cands, b.weights = b.cands[:0], b.weights[:0]
	var top int64
	for i, id := range e.Mob.Skills {
		if i >= maxPickSkills || tried&(1<<uint(i)) != 0 {
			continue
		}
		in, ok := h.SkillInfo(id)
		if !ok || (in.Phase != 0 && in.Phase != phase) || !offCooldown(e, string(id), now) || !reaches(e, at, in, clear) {
			continue
		}
		if len(b.cands) > 0 && in.Priority < top {
			continue
		}
		if len(b.cands) == 0 || in.Priority > top {
			top, b.cands, b.weights = in.Priority, b.cands[:0], b.weights[:0]
		}
		b.cands, b.weights = append(b.cands, i), append(b.weights, in.Weight)
	}
	switch len(b.cands) {
	case 0:
		return 0, false
	case 1:
		return b.cands[0], true
	}
	// Known cost (ISS-316): rng.NewCombat allocates its Source and hashes
	// the seed per draw; a non-allocating combat source is a platform
	// contract change. No skills tie in today's configuration.
	r := rng.NewCombat(uint64(e.ID), e.Mob.Draws, drawTag)
	e.Mob.Draws++
	k, err := r.WeightedPick(b.weights)
	if err != nil {
		// Unreachable with a validated book: cast.aiChoiceOf keeps every
		// weight in 1–2^32, so the sum of at most 64 is positive and fits
		// a uint64 (WeightedPick's only errors). The AI has no logging
		// path; falling back to configuration order stays deterministic.
		k = 0
	}
	return b.cands[k], true
}
