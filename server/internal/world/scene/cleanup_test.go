package scene_test

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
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
	var expired []api.EndReason
	var imported []string
	reg := registry(t, nil, map[api.HandlerID]api.EffectHandler{
		"carry_probe": carrier{state: "s1", imported: &imported, expired: &expired},
		"stay_probe":  expiring{expired: &expired},
	})
	src, dst := carryRig(t, reg), carryRig(t, reg)
	now := src.at()
	tk := zone.Tick{Seq: src.n, At: now}
	pl := src.pl
	dot := combat.NewDot("3", "keep_dot", pl.Stats, 2500, 7, now-1000, 5000, 1000)
	pl.Combat.Effects = append(pl.Combat.Effects,
		entity.Effect{Effect: "dot_fx", Status: "keep_dot", Source: src.dummy.ID, Periodic: true, Dot: dot, Ticked: 1,
			AppliedAt: now - 1000, ExpiresAt: dot.ExpiresAt, Interval: 1000, Created: 1},
		entity.Effect{Effect: "carry_fx", Handler: "carry_probe", Source: pl.ID, Stacks: 2, AppliedAt: now,
			ExpiresAt: now + 20_000, Created: 2},
		entity.Effect{Effect: "stay_fx", Handler: "stay_probe", Source: pl.ID, AppliedAt: now, ExpiresAt: now + 20_000, Created: 3})
	pl.Combat.Shields = []combat.Shield{{ID: "qmj_a2_shield#1", Kind: "qmj_a2_shield", Remaining: 500, ExpiresAt: now + 3000}}
	if err := src.sc.ApplyStatus(tk, pl, pl, "keep_test", 1, 60_000); err != nil {
		t.Fatal(err)
	}
	st, ok := src.sc.Leave(tk, 9, "c9", true)
	if !ok {
		t.Fatal("leave refused")
	}
	if len(expired) != 1 || expired[0] != api.EndMapChange {
		t.Fatalf("OnExpire on leaving %v, want MAP_CHANGE for the handler without Carrier only", expired)
	}
	assertCarried(t, st, now)
	// The rig's own swordsman makes room; one more DOT tick falls due in
	// transit.
	dst.sc.Leave(zone.Tick{Seq: dst.n, At: dst.at()}, 9, "c9", true)
	later := now + 1500
	j, err := dst.sc.Join(zone.Tick{Seq: dst.n + 1, At: later}, scene.Arrival{Character: 9, Conn: "c9", Saved: &st})
	if err != nil {
		t.Fatal(err)
	}
	assertRestored(t, j.Entity, now, imported)
}

func assertCarried(t *testing.T, st port.CharacterState, now num.Millis) {
	t.Helper()
	by := map[string]port.Status{}
	for _, x := range st.Statuses {
		by[x.Effect] = x
	}
	if d := by["dot_fx"]; d.Dot == nil || d.Ticked != 1 || d.ExpiresUnixMs != int64(now+4000) || d.FromSelf ||
		d.Dot.AppliedAt != now-1000 || d.Dot.Coefficient != 2500 {
		t.Fatalf("carried DOT %+v", d)
	}
	if h := by["carry_fx"]; h.Handler != "carry_probe" || string(h.HandlerState) != "s1" || h.Stacks != 2 ||
		h.ExpiresUnixMs != int64(now+20_000) || !h.FromSelf {
		t.Fatalf("carried handler instance %+v", h)
	}
	if _, ok := by["stay_fx"]; ok {
		t.Fatal("a handler without Carrier was carried")
	}
	if _, ok := by["keep_test"]; !ok {
		t.Fatalf("plain KEEP status missing: %+v", st.Statuses)
	}
	if len(st.Shields) != 1 || st.Shields[0].Remaining != 500 || st.Shields[0].ExpiresUnixMs != int64(now+3000) {
		t.Fatalf("carried shields %+v", st.Shields)
	}
}

func assertRestored(t *testing.T, e *entity.Entity, now num.Millis, imported []string) {
	t.Helper()
	var dot, carried *entity.Effect
	for i := range e.Combat.Effects {
		switch x := &e.Combat.Effects[i]; x.Effect {
		case "dot_fx":
			dot = x
		case "carry_fx":
			carried = x
		}
	}
	if dot == nil || !dot.Periodic || dot.Ticked != 1 || dot.Dot.ExpiresAt != now+4000 || dot.Dot.AppliedAt != now-1000 {
		t.Fatalf("restored DOT %+v: schedule and ticks kept, remaining time not reset", dot)
	}
	if carried == nil || carried.Handler != "carry_probe" || carried.Stacks != 2 || carried.ExpiresAt != now+20_000 ||
		carried.Source != e.ID {
		t.Fatalf("restored handler instance %+v", carried)
	}
	if len(imported) != 1 || imported[0] != "s1" {
		t.Fatalf("ImportCarry calls %v", imported)
	}
	if len(e.Combat.Shields) != 1 || e.Combat.Shields[0].Remaining != 500 || e.Combat.Shields[0].ExpiresAt != now+3000 {
		t.Fatalf("restored shields %+v", e.Combat.Shields)
	}
}

// carrier is a handler with the export and import interface.
type carrier struct {
	api.BaseEffect
	state    string
	imported *[]string
	expired  *[]api.EndReason
}

func (c carrier) ExportCarry(api.EffectInstance) ([]byte, bool) { return []byte(c.state), true }

func (c carrier) ImportCarry(_ api.EffectInstance, state []byte) error {
	*c.imported = append(*c.imported, string(state))
	return nil
}

func (c carrier) OnExpire(_ api.Context, _ api.EffectInstance, why api.EndReason) error {
	*c.expired = append(*c.expired, why)
	return nil
}

// expiring records its OnExpire reasons.
type expiring struct {
	api.BaseEffect
	expired *[]api.EndReason
}

func (h expiring) OnExpire(_ api.Context, _ api.EffectInstance, why api.EndReason) error {
	*h.expired = append(*h.expired, why)
	return nil
}

// carryRig is keepRig's dictionary plus a damage-over-time status kept
// across maps and every SHIELD row kept, with the given content modules.
func carryRig(t *testing.T, reg *api.Registry) *castRig {
	t.Helper()
	_, b, kit := combatKit(t)
	rows := append([]combat.StatusDef(nil), b.Combat.Params.Control.Statuses...)
	for i := range rows {
		if rows[i].Category == combat.CategoryShield {
			rows[i].KeepOnMapChange = true
		}
	}
	rows = append(rows,
		combat.StatusDef{ID: "keep_test", Category: combat.CategoryBuffStat, Stack: combat.StackRefreshElseHigh,
			Dispel: combat.DispelNone, EndRules: []combat.EndRule{combat.EndExpire}, KeepOnMapChange: true},
		combat.StatusDef{ID: "keep_dot", Category: combat.CategoryDOT, Stack: combat.StackRefreshSource,
			Dispel: combat.DispelNone, EndRules: []combat.EndRule{combat.EndExpire}, KeepOnMapChange: true})
	b.Combat.Params.Control.Statuses = rows
	bk, err := cast.NewBook(formalCombat.snap, b, kit)
	if err != nil {
		t.Fatal(err)
	}
	return newCastRigOn(t, flat{}, cast.Config{}, scene.Config{MapID: "w01", Skills: cast.New(bk, cast.Config{}), Behaviors: reg})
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
