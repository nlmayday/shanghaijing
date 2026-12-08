package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"testing"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
)

// gmCall posts one GM debug call and returns the status and body.
func gmCall(t *testing.T, base, key, method string, req *pb.GrantTestItemsRequest) (int, []byte) {
	t.Helper()
	body, err := protojson.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := http.NewRequest(http.MethodPost, base+gmapi.DebugRoutePrefix+method, bytes.NewReader(body))
	r.Header.Set(gmapi.HeaderGMKey, key)
	r.Header.Set(gmapi.HeaderSession, "smoke-session")
	r.Header.Set(gmapi.HeaderOperator, "smoke")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

// P2-S06 on the assembled process: the grant answers only on the GM port
// (the player port has no such route), refuses a non-test account, and on a
// test account creates the items and pushes the new bag view to the
// character in the world (B04 passive credit refresh).
func TestP2S06GrantOnDevStores(t *testing.T) {
	f, a, env, stop := startSmoke(t)
	defer func() { _ = stop() }()
	game, gm := "http://"+a.game.String(), "http://"+a.gm.String()
	ticket, charID := smokeAccount(t, &smokeClient{t: t, base: game})
	req := &pb.GrantTestItemsRequest{CharacterId: strconv.FormatInt(charID, 10), RequestId: "grant-1",
		Stacks:    []*pb.GrantStackSpec{{TemplateId: "mat_ref_lq", Amount: 1200}},
		Equipment: []*pb.GrantEquipmentSpec{{TemplateId: "eq_lq_wpn_qm", QualityId: "ling"}}}

	if code, b := gmCall(t, game, env["SHJ_GM_KEY"], "GrantTestItems", req); code != http.StatusNotFound {
		t.Fatalf("player port answered the GM grant: %d %s", code, b)
	}
	if code, b := gmCall(t, gm, env["SHJ_GM_KEY"], "GrantTestItems", req); code != http.StatusForbidden ||
		!bytes.Contains(b, []byte("ERROR_CODE_GM_NOT_TEST_ACCOUNT")) {
		t.Fatalf("non-test account: %d %s", code, b)
	}

	ctx := context.Background()
	if _, err := f.Pool.Exec(ctx, `UPDATE accounts SET is_test = true WHERE account_id =
		(SELECT account_id FROM characters WHERE character_id = $1)`, charID); err != nil {
		t.Fatal(err)
	}
	c, _, err := websocket.Dial(ctx, "ws://"+a.game.String()+gatewayPath, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {smokeOrigin}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.CloseNow() }()
	w := wsConn{t: t, c: c}
	w.send(&pb.Envelope{ProtocolVersion: 2, Seq: 1, RequestId: "hs", Payload: &pb.Envelope_HandshakeRequest{
		HandshakeRequest: &pb.HandshakeRequest{ProtocolVersion: 2, ClientBuild: "smoke", ConnectionTicket: ticket}}})
	w.next(func(e *pb.Envelope) bool { return e.GetHandshakeResponse() != nil })
	w.send(&pb.Envelope{ProtocolVersion: 2, Seq: 2, RequestId: "enter", Payload: &pb.Envelope_EnterWorldRequest{
		EnterWorldRequest: &pb.EnterWorldRequest{}}})
	w.next(func(e *pb.Envelope) bool { return e.GetWorldSnapshot() != nil })

	req.RequestId = "grant-2"
	code, b := gmCall(t, gm, env["SHJ_GM_KEY"], "GrantTestItems", req)
	if code != http.StatusOK {
		t.Fatalf("test account grant: %d %s", code, b)
	}
	var resp pb.GrantTestItemsResponse
	if err := protojson.Unmarshal(b, &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.GetViewRefreshed() || resp.GetResult().GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		t.Fatalf("response %v", &resp)
	}
	w.next(func(e *pb.Envelope) bool {
		for _, s := range e.GetAssetViewSync().GetStacks() {
			if s.GetTemplateId() == "mat_ref_lq" && s.GetSourceClass() == pb.SourceClass_SOURCE_CLASS_TEST {
				return true
			}
		}
		return false
	})
	var n int
	if err := f.Pool.QueryRow(ctx, `SELECT count(*) FROM items WHERE owner_character_id = $1 AND test_marked`, charID).Scan(&n); err != nil || n != 3 {
		t.Errorf("test-marked items %d (%v), want 3 (999 + 201 + one weapon)", n, err)
	}
}
