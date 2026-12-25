package scene_test

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-S07g 状态效果下发（02_requirements/05 §7.0.1；06_data/04 §5.8
// status.category）: effects reach the target and whoever sees it as
// EffectApplied on gaining, refreshing or a stack change and EffectRemoved
// with a reason on removal; damage over time sends nothing per tick
// (总指挥 2026-12-26); snapshots and appearances carry the current set.

// effectSeen is what connection c received about effects on target since
// the last take.
type effectSeen struct {
	applied []*pb.EffectApplied
	removed []*pb.EffectRemoved
}

func effectsSeen(r *castRig, c port.ConnID, target entity.ID) effectSeen {
	var out effectSeen
	for i, env := range r.fr.list {
		if r.fr.conns[i] != c {
			continue
		}
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if a := ev.GetEffectApplied(); a != nil && a.GetEffect().GetTargetEntityId() == uint64(target) {
				out.applied = append(out.applied, a)
			}
			if x := ev.GetEffectRemoved(); x != nil && x.GetTargetEntityId() == uint64(target) {
				out.removed = append(out.removed, x)
			}
		}
	}
	return out
}

func putStatus(t *testing.T, r *castRig, src, tgt *entity.Entity, status string, stacks int, dur num.Millis) {
	t.Helper()
	if err := r.sc.ApplyStatus(r.now(), src, tgt, status, stacks, dur); err != nil {
		t.Fatalf("apply %s: %v", status, err)
	}
}

// A damage over time ticking five times is one EffectApplied (GAINED, DOT,
// absolute expiry and total duration) to the target's viewers and one
// EffectRemoved (EXPIRED) at the end: no event per tick.
func TestEffectDotSendsOneAppliedNotPerTick(t *testing.T) {
	r, log := areaRig(t, nil, nil)
	at := r.at()
	r.apply(t, r.pl, r.dummy, "t_dot")
	r.ticks(140)
	if n := len(periodic(log, r.dummy.ID)); n != 5 {
		t.Fatalf("%d ticks, want 5", n)
	}
	for _, c := range []port.ConnID{"c9", "c8"} {
		got := effectsSeen(r, c, r.dummy.ID)
		if len(got.applied) != 1 {
			t.Fatalf("%s: %d EffectApplied for a 5-tick DOT, want 1", c, len(got.applied))
		}
		a := got.applied[0]
		e := a.GetEffect()
		if a.GetChange() != pb.EffectChange_EFFECT_CHANGE_GAINED || e.GetStatusId() != "poison_dot" ||
			e.GetCategory() != pb.StatusCategory_STATUS_CATEGORY_DOT || e.GetSourceEntityId() != uint64(r.pl.ID) ||
			e.GetExpiresAtUnixMs() != int64(at+5000) || e.GetDurationMs() != 5000 || e.GetStacks() != 1 || e.GetInstanceId() == 0 {
			t.Fatalf("%s: applied %v", c, a)
		}
		if len(got.removed) != 1 || got.removed[0].GetInstanceId() != e.GetInstanceId() ||
			got.removed[0].GetReason() != pb.EffectRemoveReason_EFFECT_REMOVE_REASON_EXPIRED {
			t.Fatalf("%s: removed %v", c, got.removed)
		}
	}
}

// A same-source refresh of the expiry is one EffectApplied REFRESHED on the
// same instance with the new expiry; a stack change is STACKS_CHANGED.
func TestEffectRefreshAndStacks(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	putStatus(t, r, r.pl, r.peer, "atk_down", 1, 4000)
	r.tick()
	first := effectsSeen(r, "c9", r.peer.ID).applied
	r.fr.take()
	r.ticks(10)
	again := r.at()
	putStatus(t, r, r.pl, r.peer, "atk_down", 1, 4000)
	r.tick()
	got := effectsSeen(r, "c9", r.peer.ID)
	if len(first) != 1 || len(got.applied) != 1 || len(got.removed) != 0 {
		t.Fatalf("first %v, refresh %v / %v", first, got.applied, got.removed)
	}
	a := got.applied[0]
	if a.GetChange() != pb.EffectChange_EFFECT_CHANGE_REFRESHED || a.GetEffect().GetInstanceId() != first[0].GetEffect().GetInstanceId() ||
		a.GetEffect().GetExpiresAtUnixMs() != int64(again+4000) {
		t.Fatalf("refresh %v (first %v)", a, first[0])
	}
	r.fr.take()
	putStatus(t, r, r.pl, r.peer, "poison_dot", 1, 6000)
	r.tick()
	putStatus(t, r, r.pl, r.peer, "poison_dot", 1, 6000)
	r.tick()
	var changes []pb.EffectChange
	for _, x := range effectsSeen(r, "c9", r.peer.ID).applied {
		changes = append(changes, x.GetChange())
	}
	if want := []pb.EffectChange{pb.EffectChange_EFFECT_CHANGE_GAINED, pb.EffectChange_EFFECT_CHANGE_STACKS_CHANGED}; !slices.Equal(changes, want) {
		t.Fatalf("poison layers: %v, want %v", changes, want)
	}
}

// A normal cleanse removes the status with EffectRemoved DISPELLED.
func TestEffectCleanseSendsDispelled(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	putStatus(t, r, r.pl, r.peer, "slow", 1, 9000)
	r.tick()
	put := effectsSeen(r, "c8", r.peer.ID).applied
	if len(put) != 1 {
		t.Fatalf("slow applied %v", put)
	}
	id := put[0].GetEffect().GetInstanceId()
	r.fr.take()
	r.apply(t, r.pl, r.peer, "bcd_a2_cleanse")
	r.tick()
	for _, c := range []port.ConnID{"c8", "c9"} {
		got := effectsSeen(r, c, r.peer.ID)
		if len(got.removed) != 1 || got.removed[0].GetInstanceId() != id ||
			got.removed[0].GetReason() != pb.EffectRemoveReason_EFFECT_REMOVE_REASON_DISPELLED || len(got.applied) != 0 {
			t.Fatalf("%s: %v / %v", c, got.applied, got.removed)
		}
	}
}

// atk_down (W02's attack -10%) is a stat debuff: category STAT_DEBUFF.
// The holder's own snapshot carries it (SelfState.effects), and a viewer
// that comes into view later gets it in the appearance.
func TestEffectSnapshotAndLateViewer(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	r.dummy.Move.Place(far)
	r.ticks(2)
	at := r.at()
	putStatus(t, r, r.pl, r.dummy, "atk_down", 1, 8000)
	putStatus(t, r, r.dummy, r.pl, "atk_down", 1, 8000)
	r.tick()
	self := r.sc.Snapshot(r.pl, pb.SnapshotReason_SNAPSHOT_REASON_ENTER).GetSelf().GetEffects()
	if len(self) != 1 || self[0].GetStatusId() != "atk_down" || self[0].GetCategory() != pb.StatusCategory_STATUS_CATEGORY_STAT_DEBUFF ||
		self[0].GetExpiresAtUnixMs() != int64(at+8000) || self[0].GetDurationMs() != 8000 {
		t.Fatalf("SelfState.effects %v", self)
	}
	r.fr.take()
	r.dummy.Move.Place(geom.Pt{X: start + 2000, Y: start})
	r.ticks(2)
	var app *pb.EntityAppearance
	for _, u := range updates(r.fr.takeFor("c9")) {
		for _, a := range u.GetEntered() {
			if a.GetRef().GetEntityId() == uint64(r.dummy.ID) {
				app = a
			}
		}
	}
	if app == nil {
		t.Fatal("dummy never entered view")
	}
	fx := app.GetEffects()
	if len(fx) != 1 || fx[0].GetStatusId() != "atk_down" || fx[0].GetCategory() != pb.StatusCategory_STATUS_CATEGORY_STAT_DEBUFF ||
		fx[0].GetExpiresAtUnixMs() != int64(at+8000) || fx[0].GetSourceEntityId() != uint64(r.pl.ID) {
		t.Fatalf("appearance effects %v", fx)
	}
}

// A shield is an effect too: category SHIELD, its remaining amount, its
// absolute expiry and duration; it ends with EXPIRED. Absorbing damage
// sends no EffectApplied.
func TestEffectShield(t *testing.T) {
	r, _ := healRig(t, nil)
	at := r.at()
	r.apply(t, r.pl, r.peer, "t_shield12")
	r.tick()
	got := effectsSeen(r, "c8", r.peer.ID)
	if len(got.applied) != 1 {
		t.Fatalf("shield applied %v", got.applied)
	}
	e := got.applied[0].GetEffect()
	if e.GetCategory() != pb.StatusCategory_STATUS_CATEGORY_SHIELD || e.GetShieldRemaining() != 1200 ||
		e.GetExpiresAtUnixMs() != int64(at+10_000) || e.GetDurationMs() != 10_000 || e.GetSourceEntityId() != uint64(r.pl.ID) {
		t.Fatalf("shield %v", e)
	}
	r.fr.take()
	r.ticks(220)
	got = effectsSeen(r, "c8", r.peer.ID)
	if len(got.applied) != 0 || len(got.removed) != 1 || got.removed[0].GetInstanceId() != e.GetInstanceId() ||
		got.removed[0].GetReason() != pb.EffectRemoveReason_EFFECT_REMOVE_REASON_EXPIRED {
		t.Fatalf("shield end %v / %v", got.applied, got.removed)
	}
}

// A HIGHEST status held behind a stronger source (ISS-273②): the held one
// sends nothing; when the effective one is cleansed the client sees it
// removed and the held one gained, and the effective set on the wire never
// holds two instances with one ID.
func TestEffectHeldPromotion(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	putStatus(t, r, r.pl, r.peer, "slow", 1, 9000)
	r.tick()
	putStatus(t, r, r.dummy, r.peer, "slow", 1, 6000) // weaker: held
	r.tick()
	got := effectsSeen(r, "c8", r.peer.ID)
	if len(got.applied) != 1 || len(got.removed) != 0 {
		t.Fatalf("held instance sent: %v / %v", got.applied, got.removed)
	}
	strong := got.applied[0].GetEffect().GetInstanceId()
	r.fr.take()
	r.apply(t, r.pl, r.peer, "bcd_a2_cleanse")
	r.tick()
	got = effectsSeen(r, "c8", r.peer.ID)
	if len(got.removed) != 1 || got.removed[0].GetInstanceId() != strong || len(got.applied) != 1 ||
		got.applied[0].GetChange() != pb.EffectChange_EFFECT_CHANGE_GAINED || got.applied[0].GetEffect().GetInstanceId() == strong ||
		got.applied[0].GetEffect().GetSourceEntityId() != uint64(r.dummy.ID) {
		t.Fatalf("promotion: %v / %v", got.applied, got.removed)
	}
	r.tick()
	self := r.sc.Snapshot(r.peer, pb.SnapshotReason_SNAPSHOT_REASON_ENTER).GetSelf().GetEffects()
	seen := map[uint64]bool{}
	for _, x := range self {
		if seen[x.GetInstanceId()] {
			t.Fatalf("duplicate instance %d in %v", x.GetInstanceId(), self)
		}
		seen[x.GetInstanceId()] = true
	}
	if len(self) != 1 || self[0].GetInstanceId() != got.applied[0].GetEffect().GetInstanceId() {
		t.Fatalf("effective set %v", self)
	}
}

// Death ends the statuses with HOLDER_GONE.
func TestEffectDeathSendsHolderGone(t *testing.T) {
	r, _ := areaRig(t, nil, nil)
	putStatus(t, r, r.pl, r.peer, "slow", 1, 9000)
	r.tick()
	r.fr.take()
	r.peer.Combat.HP = 1
	r.apply(t, r.pl, r.peer, "t_dot")
	r.ticks(30)
	var reasons []pb.EffectRemoveReason
	for _, x := range effectsSeen(r, "c9", r.peer.ID).removed {
		reasons = append(reasons, x.GetReason())
	}
	if len(reasons) == 0 || slices.ContainsFunc(reasons, func(x pb.EffectRemoveReason) bool {
		return x != pb.EffectRemoveReason_EFFECT_REMOVE_REASON_HOLDER_GONE
	}) {
		t.Fatalf("removal reasons at death %v", reasons)
	}
}

// mobFlags are the EntityFlagsChanged of the rig's monster that c heard.
func mobFlags(r *aiRig, c port.ConnID) [][]pb.EntityFlag {
	var out [][]pb.EntityFlag
	for i, env := range r.fr.list {
		if r.fr.conns[i] != c {
			continue
		}
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if f := ev.GetEntityFlagsChanged(); f != nil && f.GetEntityId() == uint64(r.mob.ID) {
				out = append(out, f.GetFlags())
			}
		}
	}
	return out
}

// ENTITY_FLAG_IN_COMBAT follows the monster AI: set when it takes a target
// (aggro, before its first hit lands), dropped when it gives up and walks
// home (RETURNING instead) and not set again once it is idle at home.
func TestMobInCombatFlag(t *testing.T) {
	r := newAIRig(t, aiOpts{})
	inCombat := []pb.EntityFlag{pb.EntityFlag_ENTITY_FLAG_IN_COMBAT}
	r.place(r.pl, -7900, 0)
	r.tick()
	if got := mobFlags(r, "c9"); !slices.EqualFunc(got, [][]pb.EntityFlag{inCombat}, slices.Equal) || len(r.log) != 0 {
		t.Fatalf("on aggro: %v (hits %d)", got, len(r.log))
	}
	r.fr.take()
	r.place(r.pl, -21_000, 0)
	r.tick()
	if got := mobFlags(r, "c9"); !slices.EqualFunc(got, [][]pb.EntityFlag{{pb.EntityFlag_ENTITY_FLAG_RETURNING}}, slices.Equal) {
		t.Fatalf("on giving up: %v", got)
	}
	r.fr.take()
	r.sc.Place(r.pl, geom.Pt{X: start - 30_000, Y: start})
	for i := 0; i < 300 && r.mob.Mob.State != entity.MobIdle; i++ {
		r.tick()
	}
	r.ticks(2)
	if got := mobFlags(r, "c9"); !slices.EqualFunc(got, [][]pb.EntityFlag{{}}, slices.Equal) {
		t.Fatalf("home again: %v", got)
	}
}
