package main

import (
	"fmt"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-D19 (ISS-343): Qingqiu side quests SQ105 and SQ106 on the dev stores
// with the formal configuration, through the process's asset kernel and
// the world's quest port with the facts the map loop hands out: the
// observation's MECHANIC fact (P2-A21), the personal unit's KILL fact of
// its own template (P2-A20), the heavy-hit dodge. Whether the loop would
// spawn a unit is read from the log's watches (scene/personal.go spawns
// only for a watched event). The world side itself (spawn on entering the
// circle, observation and its breaks) runs in sidequest3_world_test.go.

const (
	sq105Mechanic = "mech_sq105_echo_watched"
	sq106Guard    = "m104_sq106"
)

// throughMQ104 plays MQ101–MQ104.
func (r *chapterRig) throughMQ104() {
	r.t.Helper()
	r.throughMQ103(func() {
		r.fact(port.QuestVisitLandmark, "lm_qh_duanwei", fmt.Sprintf("landmark:%d:lm_qh_duanwei", r.char))
	})
	r.ok("accept mq104", r.accept("npc_qh_02", "mq104"))
	r.chooseFromMenu("npc_qh_02", "mq104", "dlg_mq104_m01", "mq104_ready", "mq104_nod")
	r.ok("submit mq104", r.submit("npc_qh_02", "mq104"))
}

// throughMQ105 plays MQ101–MQ105.
func (r *chapterRig) throughMQ105() {
	r.t.Helper()
	r.throughMQ104()
	r.node(3)
	r.ok("accept mq105", r.accept("npc_qm_02", "mq105"))
	r.kill("m104")
	r.fact(port.QuestMechanic, port.MechanicHeavyHitDodged,
		fmt.Sprintf("%s:w01:%d:%d:%d", port.QuestMechanic, 123_450, 77, r.char))
	r.ok("submit mq105", r.submit("npc_qm_02", "mq105"))
}

// SQ105: refused before MQ104; 白砚 gives it after. Until the carving is
// inspected the log does not watch the observation (no echo appears) and
// an early observation fact counts nothing; afterwards the watched
// observation completes it and 白砚 pays QS-A with the soul fragment and
// the codex revision awaiting their systems.
func TestP2D19SQ105OnDevStores(t *testing.T) {
	r := newChapterRig(t)
	if res := r.accept("npc_qh_02", "sq105"); res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		r.t.Fatal("sq105 accepted before mq104")
	}
	r.throughMQ104()
	r.ok("accept sq105", r.accept("npc_qh_02", "sq105"))
	if r.questLog().Watching(port.QuestMechanic, sq105Mechanic) {
		r.t.Fatal("the observation is watched before the carving")
	}
	r.fact(port.QuestMechanic, sq105Mechanic, fmt.Sprintf("observe:w01:%d:early", r.char))
	if o := r.objectiveView("sq105", "obj_sq105_watch"); o.GetCurrent() != 0 {
		r.t.Fatalf("early observation counted: %v", o)
	}
	r.interact("int_qh_sq105_scar")
	if !r.questLog().Watching(port.QuestMechanic, sq105Mechanic) {
		r.t.Fatal("the observation is not watched after the carving")
	}
	r.fact(port.QuestMechanic, sq105Mechanic, fmt.Sprintf("observe:w01:%d:1", r.char))
	r.submitSide("npc_qh_02", "sq105", 30, 12)
	if n := r.awaiting("bundle_sq105"); n != 2 {
		r.t.Errorf("%d awaiting entitlements of bundle_sq105, want 2 (soul fragment, codex)", n)
	}
}

// sq106Views is each class's line of the faction view (11 §7.2).
var sq106Views = []struct{ class, speaker, text string }{
	{"qmj", "npc_qm_02", "loc.dialogue.sq106.v01"},
	{"zyw", "npc_zy_02", "loc.dialogue.sq106.v02"},
	{"bcd", "npc_bs_01", "loc.dialogue.sq106.v03"},
	{"wly", "npc_wl_02", "loc.dialogue.sq106.v04"},
}

// SQ106 for every class: 闻溪照 gives it after MQ105; the three damage
// sites, then 顾长林 and 阿绫, then 阿绫 shows the class's own line (its
// walker as the speaker, the four lines in the log); listening to it lets
// the log watch the weakened yaowei (it appears) and the dodge; its kill
// and a dodge complete the quest and 闻溪照 pays QS-A, the tassel awaiting
// the cosmetics system.
func TestP2D19SQ106AllClassesOnDevStores(t *testing.T) {
	for _, v := range sq106Views {
		t.Run(v.class, func(t *testing.T) {
			r := newChapterRigOf(t, v.class)
			r.throughMQ105()
			r.ok("accept sq106", r.accept("npc_qm_02", "sq106"))
			r.sq106Talks()
			e := r.menuChoice("npc_qh_04", "sq106", "dlg_sq106_v", "sq106_heard")
			line := e.GetDialogue().GetLines()[0]
			if line.GetFactionClassId() != v.class || line.GetSpeakerNpcId() != v.speaker || line.GetTextKey() != v.text {
				r.t.Fatalf("%s sees %v, want %s by %s", v.class, line, v.text, v.speaker)
			}
			if n := len(r.objectiveView("sq106", "obj_sq106_view").GetFactionViews()); n != 4 {
				r.t.Errorf("the log lists %d faction lines, want 4", n)
			}
			if r.questLog().Watching(port.QuestKill, sq106Guard) {
				r.t.Fatal("the weakened yaowei is watched before the faction line")
			}
			r.ok("listen", r.choose("npc_qh_04", "dlg_sq106_v", "sq106_heard"))
			l := r.questLog()
			if !l.Watching(port.QuestKill, sq106Guard) || !l.Watching(port.QuestMechanic, port.MechanicHeavyHitDodged) {
				r.t.Fatalf("after the line the log watches %v", l.Watches)
			}
			r.fact(port.QuestMechanic, port.MechanicHeavyHitDodged,
				fmt.Sprintf("%s:w01:%d:%d:%d", port.QuestMechanic, 223_450, 91, r.char))
			r.fact(port.QuestKill, sq106Guard, fmt.Sprintf("death:w01:%d:guard", r.char))
			r.submitSide("npc_qm_02", "sq106", 30, 12)
			if n := r.awaiting("bundle_sq106"); n != 1 {
				r.t.Errorf("%d awaiting entitlements of bundle_sq106, want 1 (tassel)", n)
			}
		})
	}
}

// sq106Talks inspects the three damage sites (the talks locked before
// them) and talks to 顾长林 and 阿绫 (the faction line locked until both).
func (r *chapterRig) sq106Talks() {
	r.t.Helper()
	r.choose("npc_qh_03", "dlg_sq106_gu", "sq106_gu_nod") // locked: refused or not counted
	if o := r.objectiveView("sq106", "obj_sq106_gu"); o.GetCurrent() != 0 {
		r.t.Fatalf("顾长林's talk counted before the damage sites: %v", o)
	}
	for _, m := range []string{"int_qh_sq106_damage_1", "int_qh_sq106_damage_2", "int_qh_sq106_damage_3"} {
		r.interact(m)
	}
	gu := r.menuChoice("npc_qh_03", "sq106", "dlg_sq106_gu", "sq106_gu_nod")
	r.ok("talk 顾长林", r.choose("npc_qh_03", gu.GetDialogue().GetLines()[0].GetDialogueId(), "sq106_gu_nod"))
	ling := r.menuChoice("npc_qh_04", "sq106", "dlg_sq106_ling", "sq106_ling_nod")
	r.ok("talk 阿绫", r.choose("npc_qh_04", ling.GetDialogue().GetLines()[0].GetDialogueId(), "sq106_ling_nod"))
}

// ISS-369 (总指挥 2026-12-28): SQ106 in the other order cannot get stuck.
// The dodge fact (scene/cast.go dodges) carries the constant ref
// mech_heavy_hit_dodged and no caster: any heavy cast (feel.hit_heavy) a
// player dodges counts, the wild m104's E01 included. So once the
// weakened yaowei is beaten the log stops watching it (no more spawns,
// A20) but still watches the dodge, and a dodge from elsewhere completes
// the quest.
func TestP2D19SQ106KillBeforeDodgeOnDevStores(t *testing.T) {
	r := newChapterRig(t)
	r.throughMQ105()
	r.ok("accept sq106", r.accept("npc_qm_02", "sq106"))
	r.sq106Talks()
	r.menuChoice("npc_qh_04", "sq106", "dlg_sq106_v", "sq106_heard")
	r.ok("listen", r.choose("npc_qh_04", "dlg_sq106_v", "sq106_heard"))
	r.fact(port.QuestKill, sq106Guard, fmt.Sprintf("death:w01:%d:guard", r.char))
	l := r.questLog()
	if l.Watching(port.QuestKill, sq106Guard) {
		r.t.Fatal("the beaten yaowei is still watched (it would spawn again)")
	}
	if !l.Watching(port.QuestMechanic, port.MechanicHeavyHitDodged) {
		r.t.Fatalf("the dodge is not watched after the kill: %v", l.Watches)
	}
	// A wild m104's E01 at EL-QH-1: another root, the same fact.
	r.fact(port.QuestMechanic, port.MechanicHeavyHitDodged,
		fmt.Sprintf("%s:w01:%d:%d:%d", port.QuestMechanic, 423_450, 17, r.char))
	r.submitSide("npc_qm_02", "sq106", 30, 12)
}
