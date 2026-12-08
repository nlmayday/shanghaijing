package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// keepRig is a cast rig whose status dictionary has one more row kept
// through death and map changes (the formal data has none yet:
// DEC-2026-072).
func keepRig(t *testing.T) *castRig {
	t.Helper()
	_, b, kit := combatKit(t)
	b.Combat.Params.Control.Statuses = append(append([]combat.StatusDef(nil), b.Combat.Params.Control.Statuses...),
		combat.StatusDef{ID: "keep_test", Category: combat.CategoryBuffStat, Stack: combat.StackRefreshElseHigh,
			Dispel: combat.DispelNone, EndRules: []combat.EndRule{combat.EndExpire}, KeepOnDeath: true, KeepOnMapChange: true})
	bk, err := cast.NewBook(formalCombat.snap, b, kit)
	if err != nil {
		t.Fatal(err)
	}
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	rules := testSession
	r := newCastRigOn(t, respawnFlat{spots: []mapdata.Spot{nearSpot}}, cast.Config{}, scene.Config{MapID: "w01",
		Skills: cast.New(bk, cast.Config{}), Resolver: res, Session: &rules, Respawn: &death.Rules{Restore: 5000}})
	r.dummy.Template = "m101" // bites like newDeathRig's
	for _, e := range []*entity.Entity{r.pl, r.dummy, r.peer} {
		setStat(e, attr.StatAtkMin, 100)
		setStat(e, attr.StatAtkMax, 100)
		setStat(e, attr.StatCritMult, 15000)
		e.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	}
	return r
}

// Leaving the world saves the statuses a map change keeps with their
// absolute expiries (the others end); entering again restores the ones
// not yet expired with their remaining time.
func TestLeaveSavesStatusesJoinRestores(t *testing.T) {
	r := keepRig(t)
	now := r.at()
	tk := zone.Tick{Seq: r.n, At: now}
	if err := r.sc.ApplyStatus(tk, r.pl, r.pl, "keep_test", 1, 60_000); err != nil {
		t.Fatal(err)
	}
	if err := r.sc.ApplyStatus(tk, r.dummy, r.pl, "slow", 1, 60_000); err != nil {
		t.Fatal(err)
	}
	st, ok := r.sc.Leave(tk, 9, "c9", false)
	if !ok {
		t.Fatal("leave refused")
	}
	if len(st.Statuses) != 1 || st.Statuses[0].Status != "keep_test" || st.Statuses[0].ExpiresUnixMs != int64(now+60_000) ||
		!st.Statuses[0].FromSelf {
		t.Fatalf("saved statuses %+v, want keep_test only, expiring at %d", st.Statuses, now+60_000)
	}
	st.Statuses = append(st.Statuses, port.Status{Status: "keep_test", Effect: "old", ExpiresUnixMs: int64(now + 10_000), FromSelf: true})
	later := now + 30_000
	j, err := r.sc.Join(zone.Tick{Seq: r.n + 1, At: later}, scene.Arrival{Character: 9, Conn: "c9", Saved: &st})
	if err != nil {
		t.Fatal(err)
	}
	fx := j.Entity.Combat.Effects
	if len(fx) != 1 || fx[0].Status != "keep_test" || fx[0].ExpiresAt != now+60_000 || fx[0].Source != j.Entity.ID ||
		fx[0].ExpiresAt-later != num.Millis(30_000) {
		t.Fatalf("restored %+v, want keep_test with 30 s left, the expired one dropped", fx)
	}
}

// Death ends the statuses whose on_death is REMOVE and keeps the KEEP
// ones.
func TestDeathClearsByStatusRule(t *testing.T) {
	r := keepRig(t)
	tk := zone.Tick{Seq: r.n, At: r.at()}
	_ = r.sc.ApplyStatus(tk, r.pl, r.pl, "keep_test", 1, 600_000)
	_ = r.sc.ApplyStatus(tk, r.dummy, r.pl, "slow", 1, 600_000)
	r.killPlayer(t)
	fx := r.pl.Combat.Effects
	if r.pl.Alive || len(fx) != 1 || fx[0].Status != "keep_test" {
		t.Fatalf("alive %v, effects after death %+v, want keep_test only", r.pl.Alive, fx)
	}
}
