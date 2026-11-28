package skill

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// CastPhase is where a cast stands.
type CastPhase string

// Cast phases. A cast runs WINDUP until the commit point, RECOVERY until the
// recovery ends, then DONE; INTERRUPTED ends a cast before its commit point.
const (
	PhaseWindup      CastPhase = "WINDUP"
	PhaseRecovery    CastPhase = "RECOVERY"
	PhaseDone        CastPhase = "DONE"
	PhaseInterrupted CastPhase = "INTERRUPTED"
)

// CastState is the caller-held state of one cast. The interpreter holds no
// state: callers pass it in and keep what comes out (P1 runtime reuses it).
type CastState struct {
	Skill     build.SkillID
	StartedAt num.Millis
	Phase     CastPhase
	Committed bool
}

// CastStep is the result of advancing a cast to a time.
type CastStep struct {
	State  CastState
	Commit bool       // the commit point was crossed in this step: spend, start cooldown, resolve
	Done   bool       // the cast has ended (finished or interrupted)
	NextAt num.Millis // next boundary to step at; meaningless when Done
}

// StartCast begins a cast at a time.
func StartCast(c Contract, at num.Millis) CastState {
	return CastState{Skill: c.SkillID, StartedAt: at, Phase: PhaseWindup}
}

// StepCast advances a cast to now. Crossing the commit point (start +
// commit_at) reports Commit exactly once; the cast is done at commit point +
// recovery. An interrupted cast never commits.
func StepCast(c Contract, st CastState, now num.Millis) CastStep {
	commitAt := st.StartedAt + c.CommitAt
	endAt := commitAt + c.Recovery
	switch st.Phase {
	case PhaseInterrupted, PhaseDone:
		return CastStep{State: st, Done: true}
	}
	out := CastStep{State: st}
	if !st.Committed && now >= commitAt {
		out.Commit = true
		out.State.Committed = true
	}
	switch {
	case !out.State.Committed:
		out.State.Phase, out.NextAt = PhaseWindup, commitAt
	case now >= endAt:
		out.State.Phase, out.Done = PhaseDone, true
	default:
		out.State.Phase, out.NextAt = PhaseRecovery, endAt
	}
	return out
}

// InterruptCast ends a cast that has not reached its commit point and
// reports whether it did; after the commit point, control does not undo the
// committed effects (02_requirements/05 §7.0).
func InterruptCast(st CastState, now num.Millis) (CastState, bool) {
	if st.Committed || st.Phase != PhaseWindup {
		return st, false
	}
	st.Phase = PhaseInterrupted
	return st, true
}

// ValidateBar checks a loadout's skill bar (02_requirements/04 §2.2, §2.4):
// class active slots unlock at SlotUnlockNodes; every skill exists, belongs
// to the class, is unlocked at the node and appears once; the basic attack
// has its own slot; at most CurrentManualMax skills of the current manual,
// at most OtherManualShallowMax shallow skills of the other manual, and
// finishers only with their own manual active.
func ValidateBar(p Params, lo build.Loadout) error {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", ErrInvalidBar, fmt.Sprintf(format, args...))
	}
	slots := 0
	for _, n := range p.SlotUnlockNodes {
		if lo.Node >= n {
			slots++
		}
	}
	if len(lo.SkillBar) > slots {
		return bad("%d skills, %d slots unlocked at node %d", len(lo.SkillBar), slots, lo.Node)
	}
	if !p.manualOfClass(lo.Class, lo.Manual) {
		return bad("manual %s is not a manual of class %s", lo.Manual, lo.Class)
	}
	current, other := 0, 0
	for i, id := range lo.SkillBar {
		c, ok := p.skill(id)
		switch {
		case !ok:
			return bad("unknown skill %s", id)
		case c.Owner != string(lo.Class):
			return bad("skill %s belongs to %s", id, c.Owner)
		case c.Route == RouteBasic:
			return bad("basic attack %s has its own slot", id)
		case c.UnlockNode > lo.Node:
			return bad("skill %s unlocks at node %d", id, c.UnlockNode)
		}
		for _, prev := range lo.SkillBar[:i] {
			if prev == id {
				return bad("skill %s twice", id)
			}
		}
		switch {
		case c.Route == RouteCore:
		case c.Route == string(lo.Manual):
			current++
		case c.IsFinisher:
			return bad("finisher %s needs manual %s", id, c.Route)
		default:
			other++
		}
	}
	if current > p.CurrentManualMax || other > p.OtherManualShallowMax {
		return bad("%d current-manual and %d other-manual skills", current, other)
	}
	return nil
}

// manualOfClass reports whether some skill of the class belongs to manual m.
func (p Params) manualOfClass(class build.ClassID, m build.ManualID) bool {
	for _, c := range p.Skills {
		if c.Owner == string(class) && c.Route == string(m) {
			return true
		}
	}
	return false
}
