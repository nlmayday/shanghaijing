package econ

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// questSnapshot is the node table of 02_requirements/25 §2 (cultivation /
// spirit stone of QR-L, QR-S, QR-E, QR-F): the formula is the authority,
// the table its regression snapshot.
var questSnapshot = map[build.Node][4][2]int64{
	1: {{38, 15}, {50, 20}, {25, 10}, {63, 25}}, 2: {{38, 15}, {50, 20}, {25, 10}, {63, 25}},
	3: {{38, 15}, {50, 20}, {25, 10}, {63, 25}}, 4: {{38, 15}, {50, 20}, {25, 10}, {63, 25}},
	5: {{75, 22}, {100, 29}, {50, 15}, {125, 36}}, 6: {{75, 22}, {100, 29}, {50, 15}, {125, 36}},
	7: {{75, 22}, {100, 29}, {50, 15}, {125, 36}}, 8: {{75, 22}, {100, 29}, {50, 15}, {125, 36}},
	9: {{150, 30}, {200, 40}, {100, 20}, {250, 50}}, 12: {{150, 30}, {200, 40}, {100, 20}, {250, 50}},
	13: {{300, 43}, {400, 57}, {200, 29}, {500, 71}}, 16: {{300, 43}, {400, 57}, {200, 29}, {500, 71}},
	17: {{600, 60}, {800, 80}, {400, 40}, {1000, 100}}, 20: {{600, 60}, {800, 80}, {400, 40}, {1000, 100}},
}

var questPackageOrder = [4]QuestPackageID{"QR-L", "QR-S", "QR-E", "QR-F"}

// The four main-quest packages equal the formula of 25 §1 at every node of
// the snapshot table (nodes 1–8 are P2's).
func TestQuestPackageMatchesSnapshot(t *testing.T) {
	p := loadParams(t)
	for node, row := range questSnapshot {
		for i, id := range questPackageOrder {
			got, err := QuestPackageReward(p, node, id)
			if err != nil {
				t.Fatalf("node %d %s: %v", node, id, err)
			}
			if got.Cultivation != row[i][0] || got.SpiritStone != row[i][1] {
				t.Errorf("node %d %s = %d/%d, want %d/%d", node, id, got.Cultivation, got.SpiritStone, row[i][0], row[i][1])
			}
		}
	}
}

// Material credit is the package's share of R_i's five materials: QR-L
// 0.75, QR-S 1, QR-E 0, QR-F 1.25 (25 §1).
func TestQuestPackageMaterialCredit(t *testing.T) {
	p := loadParams(t)
	want := map[QuestPackageID]int64{"QR-L": 750, "QR-S": 1000, "QR-E": 0, "QR-F": 1250}
	for id, m := range want {
		got, err := QuestPackageReward(p, 5, id)
		if err != nil {
			t.Fatal(err)
		}
		if got.MaterialMilli != m {
			t.Errorf("%s material %d milli, want %d", id, got.MaterialMilli, m)
		}
	}
	if _, err := QuestPackageReward(p, 1, "QR-X"); !errors.Is(err, ErrUnknown) {
		t.Errorf("unknown package: %v", err)
	}
	if _, err := QuestPackageReward(p, 21, "QR-L"); !errors.Is(err, ErrUnknown) {
		t.Errorf("unknown node: %v", err)
	}
}

// Within a chapter the credit accumulates: the whole part arrives, the
// remainder carries to the next quest; what is left at the chapter's end
// is dropped (floor).
func TestChapterMaterialGrant(t *testing.T) {
	// QR-L, QR-L, QR-S, QR-F: 0.75, 1.5, 2.5, 3.75 → 0, 1, 1, 1 (3 in all, 0.75 dropped).
	var credit, granted int64
	var got []int64
	for _, c := range []int64{750, 750, 1000, 1250} {
		g, err := ChapterMaterialGrant(credit, granted, c)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, g)
		credit, granted = credit+c, granted+g
	}
	if want := []int64{0, 1, 1, 1}; len(got) != 4 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] ||
		got[3] != want[3] {
		t.Errorf("grants %v, want %v", got, want)
	}
	if granted != 3 {
		t.Errorf("chapter total %d, want 3", granted)
	}
	if _, err := ChapterMaterialGrant(500, 1, 0); err == nil {
		t.Error("more granted than credited accepted")
	}
	if _, err := ChapterMaterialGrant(0, 0, -1); err == nil {
		t.Error("negative credit accepted")
	}
}
