package band

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// pieceAt returns the index of a slot's piece.
func pieceAt(t *testing.T, lo build.Loadout, slot build.SlotID) int {
	t.Helper()
	for i, e := range lo.Equipment {
		if e.Slot == slot {
			return i
		}
	}
	t.Fatalf("no %s piece", slot)
	return -1
}

// DEC-2026-093 (23 §3; 07 §9): a loose piece of the same slot whose natural
// budget is at least a same-grade set piece's after the 20% set reserve is
// an equivalent piece; a lower-grade piece, a set piece or a slot outside
// the set is not.
func TestEquivalentPiece(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG2, 12)
	robe := lo.Equipment[pieceAt(t, lo, "robe")]
	loose := robe
	loose.SetID = ""
	cases := []struct {
		name string
		e    build.EquipmentInstance
		set  build.SetID
		want bool
	}{
		{"bao loose robe", loose, "set_qm", true},
		{"bao loose robe at aptitude 0.80", withApt(loose, 8000), "set_qm", true},
		{"bao loose robe at aptitude 0.79", withApt(loose, 7900), "set_qm", false},
		{"ling loose robe", withGrade(loose, "ling"), "set_qm", false},
		{"set piece", robe, "set_qm", false},
		{"ring is no set_qm slot", withSlot(loose, "ring"), "set_qm", false},
	}
	for _, c := range cases {
		got, err := Equivalent(p, c.e, c.set)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != c.want {
			t.Errorf("%s: equivalent %v, want %v", c.name, got, c.want)
		}
	}
}

func withApt(e build.EquipmentInstance, a num.BPS) build.EquipmentInstance {
	e.Aptitude = a
	return e
}

func withGrade(e build.EquipmentInstance, g build.Grade) build.EquipmentInstance {
	e.Grade = g
	return e
}

func withSlot(e build.EquipmentInstance, s build.SlotID) build.EquipmentInstance {
	e.Slot = s
	return e
}

// An equivalent piece stands in for a set member: the G2 ruler with its
// robe turned into a loose bao piece (three set_qm pieces) is still G2; a
// loose ling robe is not.
func TestEquivalentReplacesSetMember(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG2, 12)
	i := pieceAt(t, lo, "robe")
	lo.Equipment[i].SetID = ""
	if r := judge(t, p, lo); r.Band != build.BandG2 {
		t.Errorf("3 set pieces + 1 equivalent: band %s; unmet %v", r.Band, unmet(r, build.BandG2))
	}
	// The ruler's loose boots and necklace are set_qm slots too: as bao
	// pieces they would stand in as well, so they turn ling with the robe.
	for _, s := range []build.SlotID{"robe", "boots", "necklace"} {
		lo.Equipment[pieceAt(t, lo, s)].Grade = "ling"
	}
	if r := judge(t, p, lo); r.Band == build.BandG2 {
		t.Error("loose ling pieces stood in for bao set pieces")
	}
	g3 := ruler(t, p, "sword_shafa", build.BandG3, 20)
	g3.Equipment[pieceAt(t, g3, "boots")].SetID = ""
	if r := judge(t, p, g3); r.Band != build.BandG3 {
		t.Errorf("G3 5 set pieces + 1 equivalent: band %s; unmet %v", r.Band, unmet(r, build.BandG3))
	}
}

// Set pieces are not held to the aptitude floors (DEC-2026-093); loose
// pieces still are.
func TestSetPieceNoAptitudeFloor(t *testing.T) {
	p := loadParams(t)
	g2 := ruler(t, p, "sword_shafa", build.BandG2, 12)
	g2.Equipment[pieceAt(t, g2, "weapon")].Aptitude = 9000 // set_qm piece, key slot
	if r := judge(t, p, g2); r.Band != build.BandG2 {
		t.Errorf("G2 set weapon at 0.90: band %s; unmet %v", r.Band, unmet(r, build.BandG2))
	}
	g3 := ruler(t, p, "sword_shafa", build.BandG3, 20)
	g3.Equipment[pieceAt(t, g3, "boots")].Aptitude = 9000 // set_qm piece, other slot
	g3.Equipment[pieceAt(t, g3, "robe")].Aptitude = 9000  // set_qm piece, key slot
	if r := judge(t, p, g3); r.Band != build.BandG3 {
		t.Errorf("G3 set pieces at 0.90: band %s; unmet %v", r.Band, unmet(r, build.BandG3))
	}
	g3.Equipment[pieceAt(t, g3, "pendant")].Aptitude = 11900 // loose, key slot
	if r := judge(t, p, g3); r.Band == build.BandG3 {
		t.Error("G3 loose pendant below 1.20 accepted")
	}
}
