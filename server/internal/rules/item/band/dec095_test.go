package band

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// DEC-2026-095 (23 §3): G2 needs at least 2 real set pieces in its 4-piece
// set and G3 at least 4 in its 6-piece set, the rest may be equivalent
// pieces; G2 has no aptitude condition; G3 holds only loose pieces in the
// four key slots to 1.20.

func loosen(t *testing.T, lo build.Loadout, slots ...build.SlotID) {
	t.Helper()
	for _, s := range slots {
		lo.Equipment[pieceAt(t, lo, s)].SetID = ""
	}
}

// The G2 ruler's set_qm pieces sit on weapon, crown, robe, bracer; boots
// and necklace are loose bao pieces in set_qm slots (equivalent pieces).
func TestDEC095G2RealSetPieces(t *testing.T) {
	p := loadParams(t)
	one := ruler(t, p, "sword_shafa", build.BandG2, 12)
	loosen(t, one, "crown", "robe", "bracer")
	if r := judge(t, p, one); r.Band == build.BandG2 {
		t.Error("G2 with 1 real set piece + 3 equivalent pieces accepted")
	}
	two := ruler(t, p, "sword_shafa", build.BandG2, 12)
	loosen(t, two, "robe", "bracer")
	if r := judge(t, p, two); r.Band != build.BandG2 {
		t.Errorf("G2 with 2 real set pieces + 2 equivalent pieces: band %s; unmet %v", r.Band, unmet(r, build.BandG2))
	}
}

// G2 has no aptitude condition: low-aptitude set pieces and loose key
// slots at 1.00 and 0.90 still make G2.
func TestDEC095G2NoAptitude(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG2, 12)
	for _, s := range []build.SlotID{"weapon", "robe", "crown", "bracer"} {
		lo.Equipment[pieceAt(t, lo, s)].Aptitude = 8500
	}
	lo.Equipment[pieceAt(t, lo, "necklace")].Aptitude = 10000 // loose key slot
	lo.Equipment[pieceAt(t, lo, "pendant")].Aptitude = 9000   // loose key slot
	if r := judge(t, p, lo); r.Band != build.BandG2 {
		t.Errorf("G2 low-aptitude build: band %s; unmet %v", r.Band, unmet(r, build.BandG2))
	}
}

// G3 judges aptitude only on loose key-slot pieces (1.20): a loose ring at
// 1.00 is fine, a loose pendant at 1.15 is not.
func TestDEC095G3KeySlotAptitudeOnly(t *testing.T) {
	p := loadParams(t)
	lo := ruler(t, p, "sword_shafa", build.BandG3, 20)
	lo.Equipment[pieceAt(t, lo, "ring")].Aptitude = 10000
	if r := judge(t, p, lo); r.Band != build.BandG3 {
		t.Errorf("G3 loose ring at 1.00: band %s; unmet %v", r.Band, unmet(r, build.BandG3))
	}
	lo.Equipment[pieceAt(t, lo, "pendant")].Aptitude = 11500
	if r := judge(t, p, lo); r.Band == build.BandG3 {
		t.Error("G3 loose pendant at 1.15 accepted")
	}
}

// The G3 ruler wears six set_qm pieces: four real + two equivalent pass,
// three real + three equivalent fail.
func TestDEC095G3RealSetPieces(t *testing.T) {
	p := loadParams(t)
	four := ruler(t, p, "sword_shafa", build.BandG3, 20)
	loosen(t, four, "boots", "bracer")
	if r := judge(t, p, four); r.Band != build.BandG3 {
		t.Errorf("G3 4 real + 2 equivalent: band %s; unmet %v", r.Band, unmet(r, build.BandG3))
	}
	three := ruler(t, p, "sword_shafa", build.BandG3, 20)
	loosen(t, three, "boots", "bracer", "crown")
	if r := judge(t, p, three); r.Band == build.BandG3 {
		t.Error("G3 3 real + 3 equivalent accepted")
	}
}
