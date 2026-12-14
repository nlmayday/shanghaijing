package gateway

import (
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func npcOpenEnv(seq uint64, req string) *pb.Envelope {
	return &pb.Envelope{ProtocolVersion: 2, Seq: seq, RequestId: req, Payload: &pb.Envelope_NpcServiceOpen{
		NpcServiceOpen: &pb.NpcServiceOpen{NpcEntityId: 7}}}
}

func attrDetailEnv(seq uint64, req string) *pb.Envelope {
	return &pb.Envelope{ProtocolVersion: 2, Seq: seq, RequestId: req, Payload: &pb.Envelope_AttributeDetailRequest{
		AttributeDetailRequest: &pb.AttributeDetailRequest{}}}
}

func respawnReq(seq uint64, req string) *pb.Envelope {
	e := respawnEnv(seq)
	e.RequestId = req
	return e
}

// 地图内只读查询（NpcServiceOpen、AttributeDetailRequest 等）的回复发给了已断开的旧连接；续连后
// 同一 request_id 重发照常转发（无副作用，重复查询只是再答一次），否则客户端永远收不到回复。有副作用
// 的世界命令（复活请求）仍按 P1-B11 丢弃。
func TestReconnectDeliversResentReadOnlyQueries(t *testing.T) {
	f := newFixture(t)
	old, oldID := f.handshaken(t, "good")
	old.sendEnvelope(enterEnv(2))
	old.readEnvelope()
	old.sendEnvelope(npcOpenEnv(5, "n-5"))
	old.sendEnvelope(attrDetailEnv(6, "d-6"))
	old.sendEnvelope(respawnReq(7, "r-7"))
	barrier(t, old, 8)
	_ = old.nc.Close()
	waitFor(t, func() bool { return len(f.sessions.leaveCalls()) == 1 })

	nc, _ := f.resumed(t, "good2", oldID)
	nc.sendEnvelope(enterEnv(2))
	nc.readEnvelope()
	before := len(f.router.commands())
	nc.sendEnvelope(npcOpenEnv(3, "n-5"))
	nc.sendEnvelope(attrDetailEnv(4, "d-6"))
	nc.sendEnvelope(respawnReq(5, "r-7"))
	barrier(t, nc, 6)
	var ids []string
	for _, cmd := range f.router.commands()[before:] {
		ids = append(ids, cmd.Envelope.GetRequestId())
	}
	if strings.Join(ids, ",") != "n-5,d-6" {
		t.Errorf("delivered %v after the reconnect, want n-5 and d-6 again, r-7 dropped", ids)
	}
	if f.g.Stats().ResumeDuplicates.Load() != 1 {
		t.Errorf("ResumeDuplicates %d, want 1 (the respawn)", f.g.Stats().ResumeDuplicates.Load())
	}
}
