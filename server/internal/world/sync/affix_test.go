package sync_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/affix"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// P2-S07d (ISS-332⑤): a monster with a variant affix carries its ID and
// name key in its entity view, in the snapshot and when it enters a view
// later; one without carries none.
func TestAffixOnEntityView(t *testing.T) {
	w := newWorld(t, testBudget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	rare := w.add(entity.Monster, 0, 110_000, 100_000)
	rare.Mob.Affix = &affix.Affix{ID: "echo", NameKey: "loc.monster.affix.echo.name"}
	plain := w.add(entity.Monster, 0, 90_000, 100_000)
	w.step(see(w, pl, rare), nil, nil)
	snap := one(t, w.dl.take("c1")).GetWorldSnapshot()
	if v := snap.GetVisible(); len(v) != 1 || v[0].GetAffixId() != "echo" || v[0].GetAffixNameKey() != "loc.monster.affix.echo.name" {
		t.Fatalf("snapshot visible %v, want the echo affix", v)
	}
	w.step(see(w, pl, rare, plain)[1:], nil, nil) // only the plain one enters
	var entered []*pb.EntityAppearance
	for _, env := range w.dl.take("c1") {
		entered = append(entered, update(t, env).GetEntered()...)
	}
	if len(entered) != 1 || entered[0].GetRef().GetEntityId() != uint64(plain.ID) {
		t.Fatalf("entered %v, want the plain monster", entered)
	}
	if entered[0].GetAffixId() != "" || entered[0].GetAffixNameKey() != "" {
		t.Fatalf("plain monster carries affix %q %q", entered[0].GetAffixId(), entered[0].GetAffixNameKey())
	}
}

// A rare entering a view later carries its affix too.
func TestAffixOnEnter(t *testing.T) {
	w := newWorld(t, testBudget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	w.step(see(w, pl), nil, nil)
	w.dl.take("c1")
	rare := w.add(entity.Monster, 0, 110_000, 100_000)
	rare.Mob.Affix = &affix.Affix{ID: "rift", NameKey: "loc.monster.affix.rift.name"}
	w.step(see(w, pl, rare), nil, nil)
	var entered []*pb.EntityAppearance
	for _, env := range w.dl.take("c1") {
		entered = append(entered, update(t, env).GetEntered()...)
	}
	if len(entered) != 1 || entered[0].GetAffixId() != "rift" || entered[0].GetAffixNameKey() != "loc.monster.affix.rift.name" {
		t.Fatalf("entered %v, want the rift affix", entered)
	}
}
