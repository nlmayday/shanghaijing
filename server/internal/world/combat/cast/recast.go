package cast

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// HandlerReturnPoint is the handler key of a return point effect (乘风返影
// wly_f2_return_point): the skill opens a recast window as long as that
// row's duration_ms, and its second stage is the same skill recast. The
// kernel implements it (P2-F04, ISS-353): the window is a cast state like
// the cooldown, and the return is the kernel's movement (movement_rule
// RETURN_POINT; DEC-2026-141②: one owner per displacement).
const HandlerReturnPoint = "return_point"

// recastWindow is the second-stage window of entry e: the duration of the
// first return point effect it applies, 0 for a single-stage skill.
func recastWindow(e *Entry, effects map[string]*EffectDef) num.Millis {
	for _, id := range e.Effects {
		if d, ok := effects[id]; ok && d.Handler == HandlerReturnPoint && d.Duration > 0 {
			return d.Duration
		}
	}
	return 0
}

// recastOf is the SkillDisplay.recast of entry e (P2-C12): a two-stage
// skill is recast as itself within its window; any other skill has a
// single stage (nil).
func recastOf(e *Entry) *pb.SkillRecast {
	if e.Recast <= 0 {
		return nil
	}
	return &pb.SkillRecast{WindowMs: uint32(e.Recast), Stage2SkillId: e.Display.GetSkillId(),
		Stage2TargetRule: e.Display.GetTargetRule(), Stage2AimKind: e.Display.GetAimKind(),
		Stage2RangeMm: e.Display.GetRangeMm()}
}

// recastState is how a submission of en stands against e's windows: open
// (this is the second stage), or lapsed (a window reached its expiry and
// the timeline has not closed it yet: the skill is on cooldown).
func recastState(e *entity.Entity, en *Entry, now num.Millis) (open, lapsed bool) {
	if en.Recast <= 0 {
		return false, false
	}
	w, ok := e.Combat.RecastOf(string(en.Contract.SkillID))
	if !ok {
		return false, false
	}
	return now < w.ExpiresAt, now >= w.ExpiresAt
}

// startStage2 makes e's new cast of en its second stage when a window is
// open: the window ends now and the cooldown starts (总指挥 2026-12-26).
func startStage2(e *entity.Entity, en *Entry, now num.Millis) {
	if open, _ := recastState(e, en, now); !open {
		return
	}
	w, _ := e.Combat.CloseRecast(string(en.Contract.SkillID), now)
	e.Cast.Stage2, e.Cast.Return = true, w.Point
}

// commitSpend spends a non-basic cast's cost at its commit point and
// starts its cooldown (05 §10.4), with the two-stage exceptions (P2-F04):
// a first stage opens its window at e's position instead, with the
// cooldown length fixed now and started when the window ends; a second
// stage spends nothing (its cooldown started at the submission). It
// reports whether a window opened.
func (m *Machine) commitSpend(e *entity.Entity, en *Entry, at num.Millis) bool {
	c := &e.Cast
	if c.Stage2 {
		return false
	}
	k := c.Contract
	e.Combat.MP = max(e.Combat.MP-k.Cost, 0)
	end := skill.CooldownEnd(m.book.skill, k, num.BPS(stat(e, attr.StatCooldownReduction)), at)
	if en == nil || en.Recast <= 0 {
		e.Combat.SetCooldown(entity.Cooldown{Skill: string(k.SkillID), ReadyAt: end, Total: end - at})
		return false
	}
	e.Combat.OpenRecast(entity.RecastWindow{Skill: string(k.SkillID), ExpiresAt: at + en.Recast,
		Point: e.Move.Pos(), Cooldown: end - at})
	return true
}

// returnCommit returns a second stage's caster to its recorded point at
// the commit (02_requirements/04 §8.2 WLY-F2): not under hard control,
// within the return distance (the single displacement limit, narrowed by
// range_m), onto a standable point with no wall between (SEC-003);
// otherwise the return fails and the caster stays. It reports a return.
func (m *Machine) returnCommit(w World, e *entity.Entity) bool {
	c := &e.Cast
	if !c.Stage2 || e.Combat.CC.Hard {
		return false
	}
	from, to := e.Move.Pos(), c.Return
	if !within(from, to, m.returnReach(c.Contract)) {
		return false
	}
	g, ok := w.(Ground)
	if !ok {
		return false
	}
	if !g.Standable(to) || g.SegmentBlocked(from, to) {
		return false
	}
	if to != from {
		g.Place(e, to)
	}
	return true
}

// returnReach is the farthest a return may go: the displacement limit
// (05 §10.3), narrowed by a configured range_m.
func (m *Machine) returnReach(k skill.Contract) num.Millimetres {
	limit := skill.DashLimit(m.book.skill, k)
	if k.Range > 0 && (limit <= 0 || k.Range < limit) {
		limit = k.Range
	}
	return limit
}
