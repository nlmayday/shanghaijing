package scene_test

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// wantArts checks the 功法页 fields of a skill view (P2-A09b): the
// swordsman's two manuals in configuration order with their passives,
// the bar rules' slot unlock nodes, and the skills' unlock node, manual
// and finisher mark.
func wantArts(t *testing.T, what string, manuals []*pb.ManualDisplay, slots []uint32, skills []*pb.SkillDisplay) {
	t.Helper()
	if len(manuals) != 2 || manuals[0].GetManualId() != "qmj_sha" || manuals[1].GetManualId() != "qmj_qing" ||
		len(manuals[0].GetPassiveNodes()) != 5 || len(manuals[0].GetPassiveNodes()[0].GetEffects()) != 1 {
		t.Fatalf("%s: manuals %v", what, manuals)
	}
	if !slices.Equal(slots, []uint32{1, 2, 3}) {
		t.Fatalf("%s: slot unlock nodes %v", what, slots)
	}
	found := false
	for _, d := range skills {
		if d.GetSkillId() == "qmj_s1" {
			found = d.GetUnlockNode() == 3 && d.GetManualId() == "qmj_sha" && !d.GetIsFinisher()
		}
	}
	if !found {
		t.Fatalf("%s: qmj_s1 display missing or wrong in %v", what, skills)
	}
}

// SelfState carries the manuals, the slot unlock nodes and the skill
// display fields; so does the SelfSkillsChanged after a committed manual
// switch, and the snapshot taken after it.
func TestSelfStateCarriesArts(t *testing.T) {
	r := newLoadoutRig(t)
	r.pl.Skills.Node = 5
	r.sc.LoadoutLoaded(r.next(), 9, port.SavedLoadout{Version: 1, Found: true, Manual: "qmj_sha"}, nil)
	r.tick()
	r.fr.take()
	self := r.sc.Snapshot(r.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME).GetSelf()
	wantArts(t, "snapshot", self.GetManuals(), self.GetSlotUnlockNodes(), self.GetSkills())

	r.sc.LoadoutLoaded(r.next(), 9, port.SavedLoadout{Version: 2, Found: true, Manual: "qmj_qing"}, nil)
	r.tick()
	ch := skillChanges(r.fr.take())
	if len(ch) != 1 || ch[0].GetManualId() != "qmj_qing" {
		t.Fatalf("SelfSkillsChanged after the switch %v", ch)
	}
	wantArts(t, "after the switch", ch[0].GetManuals(), ch[0].GetSlotUnlockNodes(), ch[0].GetSkills())
	self = r.sc.Snapshot(r.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME).GetSelf()
	wantArts(t, "snapshot after the switch", self.GetManuals(), self.GetSlotUnlockNodes(), self.GetSkills())
}
