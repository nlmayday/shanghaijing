package item

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Wear requirements (P2-B07; 07 §2, 15 §7): a class weapon only for its
// class, other slots for every class; the piece's node (ceil(level/5))
// not above the wearer's realm node.
func TestWearCheck(t *testing.T) {
	p := loadParams(t)
	for _, c := range []struct {
		name     string
		template build.TemplateID
		level    int
		class    build.ClassID
		node     build.Node
		want     error
	}{
		{"own class weapon", "eq-lq-wpn-qm", 1, "sword", 1, nil},
		{"other class weapon", "eq-lq-wpn-qm", 1, "guard", 1, ErrWearClass},
		{"common slot any class", "eq-lq-robe", 5, "herb", 1, nil},
		{"piece node above wearer", "eq-lq-robe", 6, "herb", 1, ErrWearNode},
		{"piece node equal wearer", "eq-lq-robe", 6, "herb", 2, nil},
		{"piece node below wearer", "eq-lq-robe", 1, "herb", 4, nil},
		{"unknown template", "nope", 1, "herb", 1, ErrUnknown},
	} {
		err := WearCheck(p, c.template, c.level, c.class, c.node)
		if (c.want == nil) != (err == nil) || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: WearCheck = %v, want %v", c.name, err, c.want)
		}
	}
}

// Each slot is one equip slot named by its slot ID (07 §2: no second ring).
func TestEquipSlots(t *testing.T) {
	p := loadParams(t)
	got, err := EquipSlots(p, "eq-lq-ring")
	if err != nil || len(got) != 1 || got[0] != "ring" {
		t.Fatalf("EquipSlots(ring) = %v, %v", got, err)
	}
	if _, err := EquipSlots(p, "nope"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unknown template: %v", err)
	}
	all := AllEquipSlots(p)
	if len(all) != len(p.Slots) || all[0] != "weapon" {
		t.Fatalf("AllEquipSlots = %v", all)
	}
}
