package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// The chapter-1 end to end takes the client's path (总指挥 2026-12-26): the
// assembled process on the dev stores, a WebSocket client that opens the
// NPC's menu (NpcServiceOpen) and sends accept, dialogue choice and submit
// as asset commands, so each one meets the world's NPC precheck (a QUEST
// service within its distance) before the asset kernel. The test gets the
// character into reach with the GM debug Teleport (dev environment, GM
// port), next to the NPC's stand as the snapshot and views report it.

// npcReach is where the client stands from an NPC's stand: within the
// QUEST services' 3 m; npcFar is beyond it.
const (
	npcReach = 1_500
	npcFar   = 6_000
)

type chapterClient struct {
	t      *testing.T
	ws     wsConn
	gmBase string
	gmKey  string
	char   int64
	seq    uint64
	// npcs are the NPC entities seen in the snapshot and views, by npc_id.
	npcs map[string]*pb.EntityAppearance
}

// newClientChapterRig is the chapter rig whose asset commands go through
// the assembled process as a client sends them. Its own kernel and quest
// book (on the same database) read the configuration and the log and
// record the facts of the interactions, landmark and dodge.
func newClientChapterRig(t *testing.T) *chapterRig {
	t.Helper()
	f, a, env, _ := startSmoke(t)
	ticket, charID := smokeAccount(t, &smokeClient{t: t, base: "http://" + a.game.String()})
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	p, err := prepare(context.Background(), s, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(time.Now().UTC().Truncate(time.Millisecond))
	k, err := newAssetKernel(p, f.Pool, clk, id.NewSequence(7_000_000), telemetry.Nop{}, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	book, err := quest.NewBook(quest.BookDeps{Pool: f.Pool, Rules: k.quests, Clock: clk, Events: k.events,
		Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	c := &chapterClient{t: t, gmBase: "http://" + a.gm.String(), gmKey: env["SHJ_GM_KEY"], char: charID,
		npcs: map[string]*pb.EntityAppearance{}}
	c.enter(a.game.String(), ticket)
	return &chapterRig{t: t, f: f, k: k, clk: clk, char: charID, death: 4_000_000, client: c,
		qp: questPort{book: book, deliver: k.deliver, log: slog.New(slog.DiscardHandler)}}
}

func (c *chapterClient) enter(addr, ticket string) {
	c.t.Helper()
	conn, _, err := websocket.Dial(context.Background(), "ws://"+addr+gatewayPath,
		&websocket.DialOptions{HTTPHeader: http.Header{"Origin": {smokeOrigin}}})
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { _ = conn.CloseNow() })
	c.ws = wsConn{t: c.t, c: conn}
	c.send("hs", &pb.Envelope{Payload: &pb.Envelope_HandshakeRequest{HandshakeRequest: &pb.HandshakeRequest{
		ProtocolVersion: 2, ClientBuild: "chapter1", ConnectionTicket: ticket}}})
	c.next(func(e *pb.Envelope) bool { return e.GetHandshakeResponse() != nil })
	c.send("enter", &pb.Envelope{Payload: &pb.Envelope_EnterWorldRequest{EnterWorldRequest: &pb.EnterWorldRequest{}}})
	if snap := c.next(func(e *pb.Envelope) bool { return e.GetWorldSnapshot() != nil || e.GetError() != nil }); snap.GetWorldSnapshot().GetMapId() != "w01" {
		c.t.Fatalf("enter: %v", snap)
	}
}

func (c *chapterClient) send(req string, env *pb.Envelope) {
	c.t.Helper()
	c.seq++
	env.ProtocolVersion, env.Seq, env.RequestId = 2, c.seq, req
	c.ws.send(env)
}

// next reads envelopes until match accepts one, noting every NPC that
// enters view on the way.
func (c *chapterClient) next(match func(*pb.Envelope) bool) *pb.Envelope {
	c.t.Helper()
	return c.ws.next(func(e *pb.Envelope) bool {
		for _, a := range append(e.GetWorldSnapshot().GetVisible(), e.GetWorldTickUpdate().GetEntered()...) {
			if a.GetNpcId() != "" {
				c.npcs[a.GetNpcId()] = a
			}
		}
		return match(e)
	})
}

// gm posts one GM debug call on the GM port and returns status and body.
func (c *chapterClient) gm(method string, req proto.Message) (int, []byte) {
	c.t.Helper()
	body, err := protojson.Marshal(req)
	if err != nil {
		c.t.Fatal(err)
	}
	r, _ := http.NewRequest(http.MethodPost, c.gmBase+gmapi.DebugRoutePrefix+method, bytes.NewReader(body))
	r.Header.Set(gmapi.HeaderGMKey, c.gmKey)
	r.Header.Set(gmapi.HeaderSession, "chapter1-session")
	r.Header.Set(gmapi.HeaderOperator, "chapter1")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

// stand teleports the character d millimetres from npc's stand (the first
// standable of four sides) and returns the NPC's entity ID.
func (c *chapterClient) stand(npc string, d int32) uint64 {
	c.t.Helper()
	a, ok := c.npcs[npc]
	if !ok {
		c.t.Fatalf("NPC %s never seen (seen %v)", npc, len(c.npcs))
	}
	at := a.GetMove().GetPosition()
	for _, off := range [][2]int32{{d, 0}, {-d, 0}, {0, d}, {0, -d}} {
		code, _ := c.gm("Teleport", &pb.TeleportRequest{
			Target:   &pb.GmTarget{Target: &pb.GmTarget_CharacterId{CharacterId: strconv.FormatInt(c.char, 10)}},
			Position: &pb.Vec2{XMm: at.GetXMm() + off[0], YMm: at.GetYMm() + off[1]}})
		if code == http.StatusOK {
			return a.GetRef().GetEntityId()
		}
	}
	c.t.Fatalf("no standable point %d mm from %s", d, npc)
	return 0
}

// open sends NpcServiceOpen for npc and returns the answer (menu or error).
func (c *chapterClient) open(npcEntity uint64) *pb.Envelope {
	c.t.Helper()
	req := fmt.Sprintf("open-%d", c.seq+1)
	c.send(req, &pb.Envelope{Payload: &pb.Envelope_NpcServiceOpen{NpcServiceOpen: &pb.NpcServiceOpen{NpcEntityId: npcEntity}}})
	return c.next(func(e *pb.Envelope) bool { return e.GetRequestId() == req })
}

// exec walks up to npc, opens its menu as the client does, and sends the
// asset command naming the NPC's entity; it returns the result.
func (c *chapterClient) exec(npc string, body *pb.AssetCommand) *pb.AssetCommandResult {
	c.t.Helper()
	ent := c.stand(npc, npcReach)
	if m := c.open(ent); m.GetNpcServiceMenu() == nil {
		c.t.Fatalf("menu of %s from %d mm: %v", npc, npcReach, m)
	}
	switch b := body.GetBody().(type) {
	case *pb.AssetCommand_QuestAccept:
		b.QuestAccept.NpcEntityId = ent
	case *pb.AssetCommand_QuestSubmit:
		b.QuestSubmit.NpcEntityId = ent
	case *pb.AssetCommand_DialogueChoose:
		b.DialogueChoose.NpcEntityId = ent
	}
	req := body.GetRequestId()
	c.send(req, &pb.Envelope{Payload: &pb.Envelope_AssetCommand{AssetCommand: body}})
	res := c.next(func(e *pb.Envelope) bool {
		return e.GetRequestId() == req && (e.GetAssetCommandResult() != nil || e.GetError() != nil)
	})
	if res.GetError() != nil {
		c.t.Fatalf("%s at %s: %v", body.GetOperation(), npc, res.GetError())
	}
	return res.GetAssetCommandResult()
}

// farMenuRefused wants npc's menu refused WORLD_NPC_OUT_OF_RANGE from
// beyond its services' 3 m.
func (c *chapterClient) farMenuRefused(npc string) {
	c.t.Helper()
	ent := c.stand(npc, npcFar)
	if m := c.open(ent); m.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE {
		c.t.Fatalf("menu of %s from %d mm: %v", npc, npcFar, m)
	}
}
