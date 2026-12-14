package scene_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// 不在本图的角色发来带 request_id 的非移动命令（如 NpcServiceOpen）：回 WORLD_NOT_IN_MAP 给发来的连接，
// 不再静默丢弃；移动意图照旧不回（与网关投递失败时的规则一致）。
func TestCommandFromCharacterNotInMapIsAnswered(t *testing.T) {
	r := newNPCRig(t, geom.Pt{X: 24_000, Y: 25_000})
	tk := zone.Tick{Seq: 1, At: 50}
	open := &pb.Envelope{RequestId: "open-x", Payload: &pb.Envelope_NpcServiceOpen{
		NpcServiceOpen: &pb.NpcServiceOpen{NpcEntityId: uint64(r.npcIDs["npc_fx_merchant"])}}}
	r.sc.Command(tk, &port.Command{Character: 77, Conn: "c77", Envelope: open})
	got := r.fr.takeFor("c77")
	if len(got) != 1 || got[0].GetRequestId() != "open-x" ||
		got[0].GetError().GetCode() != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		t.Fatalf("frames to c77 %v, want one WORLD_NOT_IN_MAP for open-x", got)
	}
	move := &pb.Envelope{RequestId: "mv-1", Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: 1}}}
	r.sc.Command(tk, &port.Command{Character: 77, Conn: "c77", Envelope: move})
	noID := &pb.Envelope{Payload: &pb.Envelope_NpcServiceOpen{NpcServiceOpen: &pb.NpcServiceOpen{NpcEntityId: 1}}}
	r.sc.Command(tk, &port.Command{Character: 77, Conn: "c77", Envelope: noID})
	if got := r.fr.takeFor("c77"); len(got) != 0 {
		t.Fatalf("a move or a command without request_id was answered: %v", got)
	}
}

// failingDownlink refuses every frame (a full or closed connection).
type failingDownlink struct{}

func (failingDownlink) Send(port.ConnID, port.Outbound) error {
	return errors.New("send queue full")
}
func (failingDownlink) Disconnect(port.ConnID, pb.ErrorCode, string) {}

// The NPC menu that cannot be sent is logged with the character and the
// request, not swallowed.
func TestNPCMenuSendFailureIsLogged(t *testing.T) {
	buf := &bytes.Buffer{}
	sc := newScene(t, flat{}, scene.Config{MapID: "w01", Downlink: failingDownlink{}, NPCs: fixtureStands(),
		Log: log.New(buf, slog.LevelDebug)})
	var merchant entity.ID
	for _, e := range sc.Entities().All() {
		if e.Kind == entity.NPC && e.Profile.NPCID == "npc_fx_merchant" {
			merchant = e.ID
		}
	}
	if _, err := sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Alive: true,
		Move: move.NewMover(geom.Pt{X: 24_000, Y: 25_000}, 0, 0)}); err != nil {
		t.Fatal(err)
	}
	env := &pb.Envelope{RequestId: "open-1", Payload: &pb.Envelope_NpcServiceOpen{
		NpcServiceOpen: &pb.NpcServiceOpen{NpcEntityId: uint64(merchant)}}}
	sc.Command(zone.Tick{Seq: 1, At: num.Millis(50)}, &port.Command{Character: 9, Conn: "c9", Envelope: env})
	out := buf.String()
	for _, want := range []string{"NPC service menu not sent", `"character_id":9`, `"request_id":"open-1"`, "send queue full"} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q: %s", want, out)
		}
	}
}
