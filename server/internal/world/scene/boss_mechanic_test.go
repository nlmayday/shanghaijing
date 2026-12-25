package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// ISS-337② (总指挥 2026-12-26): the key mechanic, for now, is interrupting
// a heavy-cast windup with a control. On any monster with a contribution
// ledger, a player's control that interrupts its heavy cast sets the
// player's mechanic mark and counts in the mechanic part; interrupting a
// non-heavy cast, or a control that fails to interrupt (diminishing
// returns immunity, the knockback window), does neither.

// mechanicRig is a boss fight on the loot rig with the control test rows:
// the dummy is a monster bound to the formal boss contribution rule under
// its own template (no boss ID in the code path), the onlooker player 8
// does almost all the damage, the player 9 lands the controls.
type mechanicRig struct {
	*castRig
	book *loot.Book
}

func newMechanicRig(t *testing.T, template string) *mechanicRig {
	t.Helper()
	// The formal elite and normal monster skills are interruptible: false;
	// the test opens the two it casts (the hook is what is tested, not the
	// data).
	open := map[string]any{"interruptible": true}
	return newMechanicRigWith(t, template, map[string]map[string]any{"e01_m104": open, "n01_bite": open})
}

// newMechanicRigWith is newMechanicRig with the skills columns cols
// overlaid on the formal rows (nil: the formal configuration as it is).
func newMechanicRigWith(t *testing.T, template string, cols map[string]map[string]any) *mechanicRig {
	t.Helper()
	combatKit(t) // loads the formal snapshot
	src := overlaySource{Source: formalCombat.snap, effects: ccRows, skillCols: cols}
	b := bind.Bind(src)
	kit, _, err := bind.Timeline(src, b)
	if err != nil {
		t.Fatal(err)
	}
	bk, err := cast.NewBook(src, b, kit)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := loot.RulesFrom(formalCombat.snap)
	if err != nil {
		t.Fatal(err)
	}
	boss, ok := rules.ContributionOf("m108")
	if !ok {
		t.Fatal("m108 has no contribution rule")
	}
	rules.Contributions = map[string]rloot.ContributionParams{template: boss}
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	r := &mechanicRig{book: loot.NewBook(loot.NewPlanner(rules), id.NewSequence(1000), 5000)}
	rs := testSession
	cfg := scene.Config{MapID: "w01", Region: "qingqiu", Resolver: res, Session: &rs, Respawn: &death.Rules{Restore: 5000},
		Skills: cast.New(bk, cast.Config{}), Loot: r.book, SettleKill: func(lootplan.Plan) {}}
	r.castRig = newCastRigOn(t, flat{}, cast.Config{}, cfg)
	r.dummy.Template = template
	for _, e := range []*entity.Entity{r.pl, r.dummy, r.peer} {
		setStat(e, attr.StatAtkMin, 100)
		setStat(e, attr.StatAtkMax, 100)
		e.Attrs.SetAnchors(attr.NodeAnchors{Node: 1, K: 100})
	}
	// Both players are in the fight: the onlooker with the bulk of the
	// damage, the controller with one point (far below the 3% threshold).
	r.sc.DamageForTest(r.now(), r.peer, r.dummy, 100_000)
	r.sc.DamageForTest(r.now(), r.pl, r.dummy, 1)
	return r
}

// windup makes the dummy start skill on the player (the monster cast path
// ai.Host.Cast takes).
func (r *mechanicRig) windup(t *testing.T, skill build.SkillID) {
	t.Helper()
	r.tick()
	if code := r.sc.Cast(r.dummy, skill, r.pl.ID); code != 0 {
		t.Fatalf("dummy cast %s: %v", skill, code)
	}
	if !r.dummy.Cast.Active || !r.dummy.Cast.Interruptible {
		t.Fatalf("dummy cast %s active %v interruptible %v", skill, r.dummy.Cast.Active, r.dummy.Cast.Interruptible)
	}
}

func (r *mechanicRig) controller(t *testing.T) lootplan.Participant {
	t.Helper()
	_, parts := r.book.Fights().Freeze(uint64(r.dummy.ID), int64(r.at()), 0)
	for _, p := range parts {
		if p.CharacterID == int64(r.pl.Character) {
			return p
		}
	}
	t.Fatalf("the controller is no participant: %+v", parts)
	return lootplan.Participant{}
}

// qualified freezes the fight as the boss's death would and reports
// whether the controller qualifies. (A heavy interrupt also earns the
// mechanic part, so the marked controller may be over the threshold
// anyway; the mark alone qualifying is world/loot's
// TestHeavyInterruptMarksAndQualifies.)
func (r *mechanicRig) qualified(t *testing.T) bool {
	t.Helper()
	p, _ := r.book.ContributionOf(r.dummy.Template)
	_, parts := r.book.Fights().Freeze(uint64(r.dummy.ID), int64(r.at()), 0)
	for _, q := range loot.FreezeContribution(p, parts) {
		if q.CharacterID == int64(r.pl.Character) {
			if !q.MechanicMark && q.ContributionBPS >= int64(p.MinTotal) {
				t.Fatalf("unmarked controller has %d bps, the test needs it below the threshold", q.ContributionBPS)
			}
			return q.Qualified
		}
	}
	t.Fatal("the controller is no participant")
	return false
}

func TestHeavyCastInterruptSetsMechanicMark(t *testing.T) {
	r := newMechanicRig(t, "m104")
	r.windup(t, "e01_m104") // the elite heavy cast (CastStarted.heavy)
	if !r.dummy.Cast.Heavy {
		t.Fatal("e01_m104 is not a heavy cast")
	}
	r.apply(t, r.pl, r.dummy, "t_stun")
	if r.dummy.Cast.Active {
		t.Fatal("the stun did not interrupt the windup")
	}
	if q := r.controller(t); !q.MechanicMark || q.Mechanic != 1 {
		t.Fatalf("controller %+v, want the mechanic mark and one mechanic action", q)
	}
	if !r.qualified(t) {
		t.Fatal("the marked controller does not qualify")
	}
	r.tick()
	if hs := hints(&lootRig{castRig: r.castRig})["c9"]; len(hs) == 0 || !hs[len(hs)-1].GetEligible() {
		t.Fatalf("controller hints %+v, want told eligible", hs)
	}
}

func TestNonHeavyInterruptNoMechanicMark(t *testing.T) {
	r := newMechanicRig(t, "m101")
	r.windup(t, "n01_bite") // not heavy
	if r.dummy.Cast.Heavy {
		t.Fatal("n01_bite is a heavy cast")
	}
	r.apply(t, r.pl, r.dummy, "t_stun")
	if r.dummy.Cast.Active {
		t.Fatal("the stun did not interrupt the windup")
	}
	if q := r.controller(t); q.MechanicMark || q.Mechanic != 0 {
		t.Fatalf("controller %+v, want no mark", q)
	}
	if r.qualified(t) {
		t.Fatal("a non-heavy interrupt qualified the controller")
	}
}

func TestDRImmuneControlNoMechanicMark(t *testing.T) {
	r := newMechanicRig(t, "m104")
	for range 3 {
		r.apply(t, r.pl, r.dummy, "t_stun")
		r.untilGone(t, r.dummy, "stun")
	}
	r.windup(t, "e01_m104")
	r.apply(t, r.pl, r.dummy, "t_stun") // fourth: immune
	if !r.dummy.Cast.Active {
		t.Fatal("an immune control interrupted the windup")
	}
	if q := r.controller(t); q.MechanicMark || q.Mechanic != 0 {
		t.Fatalf("controller %+v, want no mark", q)
	}
}

func TestKnockbackWindowNoMechanicMark(t *testing.T) {
	r := newMechanicRig(t, "m104")
	r.apply(t, r.pl, r.dummy, "t_knock") // no cast: nothing to interrupt
	d := r.dummy.Move.Pos()
	r.sc.Place(r.pl, geom.Pt{X: d.X - 2000, Y: d.Y}) // back in reach after the push
	r.windup(t, "e01_m104")
	r.apply(t, r.pl, r.dummy, "t_knock") // inside the once-per-window
	if !r.dummy.Cast.Active {
		t.Fatal("a knockback inside the window interrupted the windup")
	}
	if q := r.controller(t); q.MechanicMark || q.Mechanic != 0 {
		t.Fatalf("controller %+v, want no mark", q)
	}
}
