package scene_test

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// settler is an effect handler whose OnExpire tries every settlement the
// context offers (damage, heal, shield, applying an effect, a ground zone)
// against the other entity and itself, and records the reasons and the
// errors it got back.
type settler struct {
	api.BaseEffect
	other   func(holder api.EntityID) api.EntityID
	reasons *[]api.EndReason
	errs    *[]error
}

func (h settler) OnExpire(ctx api.Context, e api.EffectInstance, why api.EndReason) error {
	*h.reasons = append(*h.reasons, why)
	o := h.other(e.Holder)
	try := func(err error) { *h.errs = append(*h.errs, err) }
	_, err := ctx.Damage(api.DamageSpec{Target: o, From: api.SettleRef{Effect: "qmj_q2_field"}})
	try(err)
	_, err = ctx.Heal(api.HealSpec{Target: e.Holder, From: api.SettleRef{Effect: "bcd_a2_heal"}})
	try(err)
	_, err = ctx.Shield(api.ShieldSpec{Target: e.Holder, From: api.SettleRef{Effect: "qmj_a2_shield"}})
	try(err)
	try(ctx.ApplyEffect(api.EffectSpec{Target: o, Effect: "probe_any"}))
	_, err = ctx.SpawnZone(api.ZoneSpec{Effect: "qmj_q2_field"})
	try(err)
	return nil
}

// cleanupRig: 斩风 (qmj_a1) puts probe_settle on the caster and the dummy at
// its first commit.
func cleanupRig(t *testing.T, reasons *[]api.EndReason, errs *[]error) *behaveRig {
	t.Helper()
	var r *behaveRig
	put := false
	setup := probe{name: "setup", calls: &[]string{}, commit: func(ctx api.Context, c api.Cast) error {
		if put {
			return nil
		}
		put = true
		for _, tg := range []api.EntityID{c.Caster, 3} {
			if err := ctx.ApplyEffect(api.EffectSpec{Target: tg, Effect: "probe_settle"}); err != nil {
				return err
			}
		}
		return nil
	}}
	other := func(h api.EntityID) api.EntityID {
		if h == api.EntityID(r.pl.ID) {
			return api.EntityID(r.dummy.ID)
		}
		return api.EntityID(r.pl.ID)
	}
	hs := map[api.HandlerID]api.EffectHandler{
		"probe_settle": settler{other: other, reasons: reasons, errs: errs},
		"probe_any":    api.BaseEffect{},
	}
	reg := registry(t, map[api.BehaviorID]api.SkillBehavior{"setup": setup}, hs)
	rows := []map[string]any{probeRow("probe_settle", nil), probeRow("probe_any", nil)}
	r = newBehaveRig(t, behaveOpts{reg: reg, behaviors: map[string]string{"qmj_a1": "setup"}, effects: rows})
	r.castFully("qmj_a1")
	return r
}

// ISS-271①: a status marked to keep across maps goes whole — DOTs, the
// shield's remaining amount and plain statuses, all with absolute
// expiries, the remaining time not reset on the new map; a handler
// instance follows only through an export and import interface, otherwise
// it ends with MAP_CHANGE. First release has no such rows.
func TestKeepAcrossMapsCarriesTimedState(t *testing.T) {
	t.Skip("TODO(P2-A14): ISS-271① carrying DOTs, shield amounts and handler instances across maps")
}

// ISS-271③: an effect handler ending by DEATH or MAP_CHANGE gets OnExpire
// with that reason, but the two reasons only clean up: whatever the
// handler tries, nothing is settled (no damage, heal, shield, effect or
// zone), every call is refused with ErrCleanupOnly.
func TestCleanupExpireSettlesNothing(t *testing.T) {
	for _, tc := range []struct {
		name string
		why  api.EndReason
		end  func(r *behaveRig)
	}{
		{"death", api.EndDeath, func(r *behaveRig) {
			r.ticks(40)
			r.dummy.Combat.HP = 1
			r.tick(r.cast("qmj_a0", r.dummy.ID, 0))
			r.ticks(4)
		}},
		{"map change", api.EndMapChange, func(r *behaveRig) {
			r.sc.Leave(r.cur(), r.pl.Character, r.pl.Conn, true)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reasons []api.EndReason
			var errs []error
			r := cleanupRig(t, &reasons, &errs)
			other := r.pl // the death case: the dummy's handler aims at the player
			if tc.why == api.EndMapChange {
				other = r.dummy
			}
			hits := len(r.damageOn(other.ID))
			hp, effects := other.Combat.HP, len(other.Combat.Effects)
			tc.end(r)
			if len(reasons) != 1 || reasons[0] != tc.why {
				t.Fatalf("OnExpire reasons %v, want [%s]", reasons, tc.why)
			}
			if len(errs) != 5 {
				t.Fatalf("%d settlement attempts, want 5", len(errs))
			}
			for i, err := range errs {
				if !errors.Is(err, api.ErrCleanupOnly) {
					t.Errorf("attempt %d: err %v, want ErrCleanupOnly", i, err)
				}
			}
			if n := len(r.damageOn(other.ID)); n != hits || other.Combat.HP != hp || len(other.Combat.Effects) != effects {
				t.Fatalf("settled on %d: hits %d→%d, HP %d→%d, effects %d→%d", other.ID, hits, n, hp, other.Combat.HP,
					effects, len(other.Combat.Effects))
			}
			if tc.why == api.EndDeath && len(r.dummy.Combat.Shields) != 0 {
				t.Fatalf("the dead holder got a shield: %v", r.dummy.Combat.Shields)
			}
		})
	}
}
