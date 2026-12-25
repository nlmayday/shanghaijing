package attrs_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-B07: equipment providers (architecture §3 rule A1, §4 rule I1/I2).

func gearPiece(slot, id, template string, level int) port.GearPiece {
	return port.GearPiece{EquipSlot: slot, InstanceID: id, Input: build.EquipmentInstance{TemplateID: build.TemplateID(template),
		ItemLevel: level, Grade: "ling", Aptitude: 10000}}
}

func swordsmanAt1(t testing.TB) (*attrs.Aggregator, *entity.Entity) {
	t.Helper()
	load(t)
	if err := formal.bundle.Err(bind.Item); err != nil {
		t.Fatal(err)
	}
	an, err := realm.Anchors(formal.bundle.Realm.Params, 1)
	if err != nil {
		t.Fatal(err)
	}
	ag, err := attrs.New(formal.bundle.Attr.Params)
	if err != nil {
		t.Fatal(err)
	}
	e := &entity.Entity{Kind: entity.Player, Alive: true}
	e.Attrs.SetAnchors(an)
	e.Attrs.Put(attrs.Realm{Params: formal.bundle.Realm.Params, Node: 1, Class: swordsman, Base: formal.base})
	if _, err := ag.Refresh(e); err != nil {
		t.Fatal(err)
	}
	return ag, e
}

func refreshGear(t *testing.T, ag *attrs.Aggregator, e *entity.Entity, g port.Gear) [attr.NumStats]int64 {
	t.Helper()
	attrs.PutGear(e, formal.bundle.Item.Params, g)
	if _, err := ag.Refresh(e); err != nil {
		t.Fatal(err)
	}
	return e.Stats.Values
}

// Wearing, removing and wearing again: the bare panel comes back field by
// field and the worn panel is the same as the first time (no reverse
// arithmetic); the order of the pieces does not matter; the weapon raises
// attack by its base value.
func TestGearWholeRecompute(t *testing.T) {
	ag, e := swordsmanAt1(t)
	bare := e.Stats.Values
	set := port.Gear{Version: 1, Pieces: []port.GearPiece{gearPiece("weapon", "1", "eq_lq_wpn_qm", 1),
		gearPiece("robe", "2", "eq_lq_robe", 1)}}
	worn := refreshGear(t, ag, e, set)
	if worn == bare {
		t.Fatal("wearing changed nothing")
	}
	if got := refreshGear(t, ag, e, port.Gear{Version: 2}); got != bare {
		t.Fatalf("after removing all:\n%v\nbare:\n%v", got, bare)
	}
	again := refreshGear(t, ag, e, port.Gear{Version: 3, Pieces: set.Pieces})
	if again != worn {
		t.Fatalf("worn again differs:\n%v\n%v", again, worn)
	}
	reversed := port.Gear{Version: 4, Pieces: []port.GearPiece{set.Pieces[1], set.Pieces[0]}}
	if got := refreshGear(t, ag, e, reversed); got != worn {
		t.Fatal("piece order changed the panel")
	}
	i, _ := attr.StatAtkMin.Index()
	j, _ := attr.StatAtkMax.Index()
	if worn[i] <= bare[i] || worn[j] <= bare[j] {
		t.Fatalf("attack %d-%d bare %d-%d", worn[i], worn[j], bare[i], bare[j])
	}
	t.Logf("node 1 swordsman ATK %d-%d bare, %d-%d with eq_lq_wpn_qm level 1 ling 1.00", bare[i], bare[j], worn[i], worn[j])
}

// A preview with a piece swapped in gives exactly the panel the swap then
// produces (CORE-004: the comparison and the change use one formula).
func TestGearPreviewMatchesRefresh(t *testing.T) {
	ag, e := swordsmanAt1(t)
	refreshGear(t, ag, e, port.Gear{Version: 1, Pieces: []port.GearPiece{gearPiece("weapon", "1", "eq_lq_wpn_qm", 1)}})
	next := gearPiece("weapon", "9", "eq_lq_wpn_qm", 5)
	prev, err := ag.Preview(e, attrs.Equipment{Params: formal.bundle.Item.Params, Piece: next})
	if err != nil {
		t.Fatal(err)
	}
	got := refreshGear(t, ag, e, port.Gear{Version: 2, Pieces: []port.GearPiece{next}})
	if prev.Values != got {
		t.Fatalf("preview %v, after %v", prev.Values, got)
	}
}

// A piece the item rules cannot read fails the recomputation and keeps the
// previous panel (the loop retries, never half-applies).
func TestGearBadPiece(t *testing.T) {
	ag, e := swordsmanAt1(t)
	before := e.Stats
	attrs.PutGear(e, formal.bundle.Item.Params, port.Gear{Version: 1, Pieces: []port.GearPiece{gearPiece("weapon", "1", "nope", 1)}})
	if _, err := ag.Refresh(e); err == nil {
		t.Fatal("unknown template aggregated")
	}
	if e.Stats.Values != before.Values || e.Stats.PanelVersion != before.PanelVersion {
		t.Fatal("a failed recomputation changed the panel")
	}
}
