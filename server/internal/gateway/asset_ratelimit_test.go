package gateway

import (
	"fmt"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func assetEnv(seq uint64, req string) *pb.Envelope {
	return &pb.Envelope{ProtocolVersion: 2, Seq: seq, RequestId: req, Payload: &pb.Envelope_AssetCommand{
		AssetCommand: &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE}}}
}

func pickupEnv(seq uint64, req string) *pb.Envelope {
	return &pb.Envelope{ProtocolVersion: 2, Seq: seq, RequestId: req, Payload: &pb.Envelope_PickupRequest{
		PickupRequest: &pb.PickupRequest{DropIds: []string{"1"}}}}
}

func queryEnv(seq uint64, req string) *pb.Envelope {
	return &pb.Envelope{ProtocolVersion: 2, Seq: seq, RequestId: req, Payload: &pb.Envelope_AssetResultQuery{
		AssetResultQuery: &pb.AssetResultQuery{RequestId: req}}}
}

// P2-B03 测试先行（SEC-005）：网关把资产命令归入“拾取”“背包、仓库、穿戴”两个命令类的令牌桶；
// 超限被拒. Each class has its own bucket (burst 20 in the fixture, from
// anti_cheat_rules.rate_buckets); the over-limit command gets RATE_LIMITED
// with its request_id and a security.rate.limited event of its class.
func TestAssetCommandClassesHaveTheirBucketsSEC005(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	s := uint64(2)
	for i := range 21 {
		c.sendEnvelope(assetEnv(s, fmt.Sprintf("a-%d", i)))
		s++
	}
	if e := c.readEnvelope(); e.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_RATE_LIMITED || e.GetRequestId() != "a-20" {
		t.Fatalf("21st asset command: %v", e)
	}
	for i := range 21 {
		c.sendEnvelope(pickupEnv(s, fmt.Sprintf("p-%d", i)))
		s++
	}
	if e := c.readEnvelope(); e.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_RATE_LIMITED || e.GetRequestId() != "p-20" {
		t.Fatalf("21st pickup: %v", e)
	}
	barrier(t, c, s)
	if n := len(f.router.commands()); n != 40 {
		t.Errorf("%d commands delivered, want 20 asset commands and 20 pickups", n)
	}
	evs := f.events.named("security.rate.limited")
	if len(evs) != 2 {
		t.Fatalf("%d rate.limited events, want 2", len(evs))
	}
	for i, want := range []string{"INVENTORY", "PICKUP"} {
		if cls, _ := fieldOf(evs[i], "command_class"); cls.Str != want {
			t.Errorf("event %d class %q, want %q", i, cls.Str, want)
		}
	}
}

// SEC-005, 05_technology/01 §8.2: a repeated request_id is answered by
// idempotency downstream and does not count toward the limit — no token,
// no rejection, no violation hit. Result queries are not in either bucket.
func TestRepeatedAssetRequestIDNotCountedSEC005(t *testing.T) {
	f := newFixture(t)
	c, _ := f.handshaken(t, "good")
	s := uint64(2)
	for i := range 20 {
		c.sendEnvelope(assetEnv(s, fmt.Sprintf("a-%d", i)))
		s++
	}
	c.sendEnvelope(assetEnv(s, "a-0")) // the client's retry of a command already admitted
	s++
	c.sendEnvelope(queryEnv(s, "a-1"))
	s++
	barrier(t, c, s)
	s++
	if n := len(f.router.commands()); n != 22 {
		t.Fatalf("%d delivered, want 20 + the repeat + the query", n)
	}
	if n := len(f.events.named("security.rate.limited")); n != 0 {
		t.Errorf("%d rate.limited events for a repeated request_id", n)
	}
	c.sendEnvelope(assetEnv(s, "a-new"))
	if e := c.readEnvelope(); e.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_RATE_LIMITED || e.GetRequestId() != "a-new" {
		t.Errorf("a new request_id over the limit: %v", e)
	}
}
