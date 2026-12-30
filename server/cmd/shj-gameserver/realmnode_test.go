package main

import (
	"context"
	"fmt"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// noProgressRefresh is a world counting the realm reloads it is asked
// for (ISS-408: one per committed GM node set); inMap answers as if the
// character were in a map.
type noProgressRefresh struct {
	asked []port.CharacterID
	inMap bool
}

func (n *noProgressRefresh) ReloadRealm(_ context.Context, c port.CharacterID) (bool, error) {
	n.asked = append(n.asked, c)
	return n.inMap, nil
}

// P2-S06b (总指挥 2026-12-25): a test account's new character plays chapter 1
// on the dev stores with every node gate (MQ103 node 2, MQ105 node 3,
// MQ106 node 4) opened by the GM realm node command as the game server
// assembles it, not by a direct write: the quest accept gate reads the
// node the command committed, and one node below it still refuses.
func TestP2S06bChapterGatesOpenWithTheGMRealmNode(t *testing.T) {
	r := newChapterRig(t)
	if _, err := r.f.Pool.Exec(context.Background(), `UPDATE accounts SET is_test = true WHERE account_id = $1`, r.acct); err != nil {
		t.Fatal(err)
	}
	w := &noProgressRefresh{}
	setter, err := realmNodesWith(r.k, r.f.Pool, r.clk, w, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	sets := 0
	r.setNode = func(n int) {
		r.t.Helper()
		sets++
		resp, err := setter.SetTestRealmNode(context.Background(), port.GMCaller{SessionID: "s", Operator: "ch1-gm"},
			&pb.SetTestRealmNodeRequest{CharacterId: fmt.Sprint(r.char), RequestId: fmt.Sprintf("gm-node-%d", sets),
				Node: uint32(n)})
		if err != nil || resp.GetToNode() != uint32(n) || resp.GetProgressRefreshed() {
			r.t.Fatalf("GM node %d: %v %v", n, resp, err)
		}
	}
	r.ok("accept mq101", r.accept("npc_qh_01", "mq101"))
	r.ok("meet", r.choose("npc_qh_01", "dlg_mq101_c01", "mq101_reply"))
	r.ok("submit mq101", r.submit("npc_qh_01", "mq101"))
	r.ok("accept mq102", r.accept("npc_qh_01", "mq102"))
	for _, m := range []string{"int_qh_mq102_1", "int_qh_mq102_2", "int_qh_mq102_3"} {
		r.interact(m)
	}
	r.chapterTail()
	if sets != 6 || len(w.asked) != 6 {
		t.Fatalf("%d GM sets, %d world refreshes; want 6 each", sets, len(w.asked))
	}
	var audits int
	if err := r.f.Pool.QueryRow(context.Background(), `SELECT count(*) FROM gm_realm_node_sets WHERE character_id = $1
		AND operator = 'ch1-gm'`, r.char).Scan(&audits); err != nil || audits != 6 {
		t.Fatalf("%d audit rows (%v), want 6", audits, err)
	}
}

// A formal account's character is refused through the assembled command
// and its node stays where it was.
func TestP2S06bGMRealmNodeRefusesAFormalAccount(t *testing.T) {
	r := newChapterRig(t)
	w := &noProgressRefresh{inMap: true}
	setter, err := realmNodesWith(r.k, r.f.Pool, r.clk, w, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	_, err = setter.SetTestRealmNode(context.Background(), port.GMCaller{SessionID: "s", Operator: "gm"},
		&pb.SetTestRealmNodeRequest{CharacterId: fmt.Sprint(r.char), RequestId: "gm-formal", Node: 4})
	if port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT {
		t.Fatalf("formal account: %v, want GM_NOT_TEST_ACCOUNT", err)
	}
	if len(w.asked) != 0 {
		t.Fatalf("refused set posted %d realm reloads, want none", len(w.asked))
	}
	if res := r.accept("npc_qh_01", "mq101"); res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("accept mq101 after the refusal: %v", res)
	}
	var n int
	err = r.f.Pool.QueryRow(context.Background(), `SELECT coalesce((SELECT realm_node FROM character_progress
		WHERE character_id = $1), 1)`, r.char).Scan(&n)
	if err != nil || n != 1 {
		t.Fatalf("node %d (%v) after the refusal, want 1", n, err)
	}
}

// ISS-408 后续: a committed set on an online test character posts exactly
// one realm reload to its map loop and answers progress_refreshed; the
// replay of the same request posts none.
func TestISS408GMRealmNodePostsOneReload(t *testing.T) {
	r := newChapterRig(t)
	if _, err := r.f.Pool.Exec(context.Background(), `UPDATE accounts SET is_test = true WHERE account_id = $1`, r.acct); err != nil {
		t.Fatal(err)
	}
	w := &noProgressRefresh{inMap: true}
	setter, err := realmNodesWith(r.k, r.f.Pool, r.clk, w, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	req := &pb.SetTestRealmNodeRequest{CharacterId: fmt.Sprint(r.char), RequestId: "gm-online", Node: 3}
	for i := range 2 {
		resp, err := setter.SetTestRealmNode(context.Background(), port.GMCaller{SessionID: "s", Operator: "gm"}, req)
		if err != nil || resp.GetToNode() != 3 || resp.GetProgressRefreshed() != (i == 0) {
			t.Fatalf("set %d: %v %v", i, resp, err)
		}
	}
	if len(w.asked) != 1 || w.asked[0] != port.CharacterID(r.char) {
		t.Fatalf("realm reloads %v, want one for %d", w.asked, r.char)
	}
}
