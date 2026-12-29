package combat

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// DotInstance is one damage-over-time effect (02_requirements/05 §8). It
// keeps the attacker snapshot taken at commit: attack and damage bonus (and
// every other attacker-side stat) are locked; target defense, vulnerability
// and scene are read on each tick.
type DotInstance struct {
	Source       string
	StatusID     string
	Attacker     attr.Snapshot // locked at commit
	Coefficient  num.RatioFP
	Flat         int64
	Stacks       int        // layers (LAYERS statuses); 0 counts as one layer
	AppliedAt    num.Millis // ticks are scheduled from here
	ExpiresAt    num.Millis
	Interval     num.Millis
	CanCrit      bool // §8 defaults: false
	CanLifesteal bool
	CanTrigger   bool
}

// NewDot locks the attacker snapshot and schedules ticks from appliedAt.
func NewDot(source, statusID string, attacker attr.Snapshot, coef num.RatioFP, flat int64, appliedAt, duration, interval num.Millis) DotInstance {
	return DotInstance{
		Source: source, StatusID: statusID, Attacker: attacker,
		Coefficient: coef, Flat: flat,
		AppliedAt: appliedAt, ExpiresAt: appliedAt + duration, Interval: interval,
	}
}

// TotalTicks is floor(duration / interval) (§8; effects.tick_count_rounding=FLOOR).
func (d DotInstance) TotalTicks() int64 {
	return d.TicksUntil(d.ExpiresAt)
}

// TicksUntil counts the ticks landed by time t: the first tick comes one
// full interval after application, a tick at exactly t counts, and no tick
// lands after expiry.
func (d DotInstance) TicksUntil(t num.Millis) int64 {
	if d.Interval <= 0 {
		return 0
	}
	end := min(t, d.ExpiresAt)
	if end < d.AppliedAt {
		return 0
	}
	n, _ := num.DivFloor(int64(end-d.AppliedAt), int64(d.Interval))
	return n
}

// RefreshDot applies a same-source refresh: the expiry moves to the new
// one, the tick schedule stays, so no tick is added (§8).
func RefreshDot(old, fresh DotInstance) (DotInstance, error) {
	if old.Source != fresh.Source {
		return old, fmt.Errorf("%w: refresh from source %q of a DOT from %q", ErrInvalidInput, fresh.Source, old.Source)
	}
	out := old
	out.ExpiresAt = max(old.ExpiresAt, fresh.ExpiresAt)
	return out, nil
}

// DotTickInput is the per-tick context.
type DotTickInput struct {
	Target        attr.Snapshot // current target panel
	TargetAnchors attr.NodeAnchors
	Scene         SceneType // current scene
	EventID       uint64
	Seq           uint64
}

// DotTick resolves one tick through the single damage pipeline (rule D1)
// with the locked attacker snapshot. Ticks are never blocked (§4.3) and do
// not crit unless the effect allows it. A layered DOT resolves one hit at
// coefficient × layers.
func DotTick(p Params, d DotInstance, in DotTickInput, s contract.Streams) (HitResult, error) {
	return ResolveHit(p, d.HitInput(in), s)
}

// HitInput is the hit one tick of d resolves (DotTick's input), for the
// settlement terms of a tick (HitTerms, rule D2).
func (d DotInstance) HitInput(in DotTickInput) HitInput {
	layers := max(d.Stacks, 1) // each layer adds the per-layer coefficient (04§7.3)
	return HitInput{
		EventID:       in.EventID,
		HitSeq:        in.Seq,
		Attacker:      d.Attacker,
		Target:        in.Target,
		TargetAnchors: in.TargetAnchors,
		Coefficient:   d.Coefficient * num.RatioFP(layers),
		FlatDamage:    d.Flat * int64(layers),
		Scene:         in.Scene,
		Blockable:     false,
		CanCrit:       d.CanCrit,
	}
}

// SettleRemaining turns the ticks of d not landed yet into the one
// instance whose single DotTick settles them early (04 §7.2 百毒归炉;
// combat-and-items.md 合同变更 2026-12-30): the per-tick coefficient and
// flat damage times the remaining ticks, times ratio, rounded down. The
// attacker snapshot, layers and flags stay (DotTick multiplies the layers
// as for a tick). It returns the remaining tick count; nothing left, a
// ratio outside (0, 1] or a negative count is refused.
func SettleRemaining(d DotInstance, landed int64, ratio num.RatioFP) (DotInstance, int64, error) {
	left := d.TotalTicks() - landed
	if landed < 0 || left <= 0 || ratio <= 0 || ratio > num.RatioOne {
		return d, 0, fmt.Errorf("%w: settle %d of %d ticks at ratio %d", ErrInvalidInput, left, d.TotalTicks(), ratio)
	}
	coef, err := (d.Coefficient * num.RatioFP(left)).Mul(ratio, num.Floor)
	if err != nil {
		return d, 0, fmt.Errorf("combat: settle remaining coefficient: %w", err)
	}
	flat, err := ratio.Apply(d.Flat*left, num.Floor)
	if err != nil {
		return d, 0, fmt.Errorf("combat: settle remaining flat: %w", err)
	}
	out := d
	out.Coefficient, out.Flat = coef, flat
	return out, left, nil
}
