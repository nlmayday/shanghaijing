package main

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/landmarkdb"
	"github.com/nlmayday/shanghaijing/server/internal/world/igroup"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-D18 (ISS-343): Qingqiu side quests SQ102 and SQ107 on the dev stores
// with the formal configuration. The ordered groups' steps run as the map
// loop runs them (world/scene interact.go: only while an objective waits
// for the group's mechanic event; igroup.Step on the formal group; the
// last step hands out the MECHANIC fact rooted per character, map and
// group, world/quest.go); SQ107 is accepted by walking into 断尾石 after
// MQ103 (P2-B20, the landmark transaction then the VISIT_LANDMARK fact).

// walkInto discovers landmark lm on w01 (the world's landmark transaction,
// landmarkdb) and records the entry through the quest port, as the world
// does on every walk-in (ISS-362).
func (r *chapterRig) walkInto(lm string) {
	r.t.Helper()
	root := fmt.Sprintf("landmark:%d:%s", r.char, lm)
	if _, err := landmarkdb.New(r.f.Pool, r.clk).ActivateWaystone(context.Background(), port.WaystoneActivation{
		Character: port.CharacterID(r.char), RequestID: root, LandmarkID: lm, Map: "w01", Plain: true}); err != nil {
		r.t.Fatalf("discover %s: %v", lm, err)
	}
	r.fact(port.QuestVisitLandmark, lm, root)
}

// unwatched is the outcome of a group step nobody waits for: the loop
// answers WORLD_INTERACT_CONDITION_UNMET and keeps no step.
const unwatched igroup.Outcome = 0

// step interacts with marker of an ordered group of w01 as the loop does.
func (r *chapterRig) step(marker string) igroup.Outcome {
	r.t.Helper()
	g, ok := r.groups.Of("w01", marker)
	if !ok {
		r.t.Fatalf("%s is in no ordered group of w01", marker)
	}
	if !r.questLog().Watching(port.QuestMechanic, g.Mechanic) {
		return unwatched
	}
	p, out := g.Step(r.steps[g.ID], marker)
	if out == igroup.Refused {
		return out
	}
	r.steps[g.ID] = p
	if out == igroup.Completed || out == igroup.AlreadyComplete {
		r.fact(port.QuestMechanic, g.Mechanic, fmt.Sprintf("igroup:%d:w01:%s", r.char, g.ID))
	}
	return out
}

func (r *chapterRig) wantSteps(want []igroup.Outcome, markers ...string) {
	r.t.Helper()
	var got []igroup.Outcome
	for _, m := range markers {
		got = append(got, r.step(m))
	}
	if !slices.Equal(got, want) {
		r.t.Fatalf("steps %v: outcomes %v, want %v", markers, got, want)
	}
}

// state is questID's state for the character.
func (r *chapterRig) state(questID string) quest.State {
	r.t.Helper()
	st, err := r.k.quests.States(context.Background(), r.f.Pool, r.char)
	if err != nil {
		r.t.Fatal(err)
	}
	return st[questID]
}

// bagAmount is the character's amount of template held as bound stacks.
func (r *chapterRig) bagAmount(template string) int64 {
	r.t.Helper()
	var n int64
	if err := r.f.Pool.QueryRow(context.Background(), `SELECT coalesce(sum(amount), 0) FROM items
		WHERE owner_character_id = $1 AND template_id = $2 AND binding = 'CHARACTER'`, r.char, template).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

// The lamps one to four light in moon-phase order (由缺至圆); a wrong lamp
// resets the group (RESET). Fixed order: the group waits for the resin and
// the lamp base.
var (
	sq102Lamps   = []string{"int_qh_sq102_lamp_1", "int_qh_sq102_lamp_2", "int_qh_sq102_lamp_3", "int_qh_sq102_lamp_4"}
	sq107Mirrors = []string{"int_qh_sq107_mirror_1", "int_qh_sq107_mirror_2", "int_qh_sq107_mirror_3"}
	adv, done    = igroup.Advanced, igroup.Completed
)

// SQ102: refused before MQ102 (temporary prerequisite: SQ101 not entered),
// 阿绫 gives it after; the lamps do nothing before the resin and the lamp
// base; a wrong lamp resets; in order they light, the quest completes and
// 阿绫 pays QS-B, one bound 青石砂 and the codex entry awaits its system.
func TestP2D18SQ102OnDevStores(t *testing.T) {
	r := newChapterRig(t)
	if res := r.accept("npc_qh_04", "sq102"); res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		r.t.Fatal("sq102 accepted before mq102")
	}
	r.throughMQ102()
	r.ok("accept sq102", r.accept("npc_qh_04", "sq102"))
	r.wantSteps([]igroup.Outcome{unwatched}, sq102Lamps[0])
	for _, m := range []string{"int_qh_sq102_resin_1", "int_qh_sq102_resin_2", "int_qh_sq102_resin_3"} {
		r.interact(m)
	}
	r.wantSteps([]igroup.Outcome{unwatched}, sq102Lamps[0])
	r.interact("int_qh_sq102_base")
	r.wantSteps([]igroup.Outcome{adv, igroup.Reset}, sq102Lamps[0], sq102Lamps[2])
	if o := r.objectiveView("sq102", "obj_sq102_lamps"); o.GetCurrent() != 0 {
		r.t.Fatalf("lamps %v after a reset", o)
	}
	r.wantSteps([]igroup.Outcome{adv, adv, adv, done}, sq102Lamps...)
	mat := r.bagAmount("mat_ref_lq")
	r.submitSide("npc_qh_04", "sq102", 25, 10)
	if got := r.bagAmount("mat_ref_lq") - mat; got != 1 {
		r.t.Errorf("sq102 granted %d bound mat_ref_lq, want 1", got)
	}
	if n := r.awaiting("bundle_sq102"); n != 1 {
		r.t.Errorf("%d awaiting entitlements of bundle_sq102, want 1 (codex)", n)
	}
}

// SQ107: walking into 断尾石 during MQ103 accepts nothing; after MQ103 it
// is TRIGGERABLE (not accepted at any NPC) and the next walk-in accepts
// it. Moon on the water, then the mirrors (a wrong one resets), then the
// waymark complete it; without a submit NPC it is delivered by itself.
func TestP2D18SQ107AutoAcceptOnDevStores(t *testing.T) {
	r := newChapterRig(t)
	r.throughMQ103(func() { r.walkInto("lm_qh_duanwei") })
	if st := r.state("sq107"); st != quest.Triggerable {
		r.t.Fatalf("sq107 %s after mq103 (walked in during it), want TRIGGERABLE", st)
	}
	if res := r.accept("npc_qh_04", "sq107"); res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		r.t.Fatal("sq107 accepted at an NPC")
	}
	c0, s0 := r.sideTotals()
	mat := r.bagAmount("mat_ref_lq")
	r.walkInto("lm_qh_duanwei")
	if st := r.state("sq107"); st != quest.Active {
		r.t.Fatalf("sq107 %s after walking into 断尾石, want ACTIVE", st)
	}
	r.walkInto("lm_qh_duanwei") // again: no second instance
	r.wantSteps([]igroup.Outcome{unwatched}, sq107Mirrors[0])
	r.interact("int_qh_sq107_pool")
	r.wantSteps([]igroup.Outcome{adv, igroup.Reset}, sq107Mirrors[0], sq107Mirrors[2])
	r.wantSteps([]igroup.Outcome{adv, adv, done}, sq107Mirrors...)
	r.interact("int_qh_sq107_waymark")
	r.questLog() // the log delivers quests without a submit NPC first (P2-B14)
	if st := r.state("sq107"); st != quest.Completed {
		r.t.Fatalf("sq107 %s after the waymark", st)
	}
	c1, s1 := r.sideTotals()
	if c1-c0 != 25 || s1-s0 != 10 || r.bagAmount("mat_ref_lq")-mat != 1 {
		r.t.Fatalf("sq107 granted %d / %d / %d material, want 25 / 10 / 1", c1-c0, s1-s0, r.bagAmount("mat_ref_lq")-mat)
	}
	if n := r.awaiting("bundle_sq107"); n != 1 {
		r.t.Errorf("%d awaiting entitlements of bundle_sq107, want 1 (codex)", n)
	}
	var n int
	if err := r.f.Pool.QueryRow(context.Background(), `SELECT count(*) FROM quest_instances
		WHERE character_id = $1 AND quest_id = 'sq107'`, r.char).Scan(&n); err != nil || n != 1 {
		r.t.Fatalf("%d sq107 instances (%v), want 1", n, err)
	}
}
