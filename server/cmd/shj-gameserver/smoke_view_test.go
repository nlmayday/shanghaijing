package main

import (
	"context"
	"net/http"
	"runtime"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// viewAccount registers name, creates character char and selects it.
func viewAccount(t *testing.T, c *smokeClient, name, char string) string {
	t.Helper()
	if code := c.call("Register", &pb.RegisterRequest{RequestId: "r-" + name, AccountName: name, Password: smokePass,
		DeviceId: "dev-" + name, AgreementVersion: agreementVersion(t, c)}, &pb.RegisterResponse{}); code != http.StatusOK {
		t.Fatalf("register %s %d", name, code)
	}
	var login pb.LoginResponse
	if code := c.call("Login", &pb.LoginRequest{AccountName: name, Password: smokePass, DeviceId: "dev-" + name}, &login); code != http.StatusOK {
		t.Fatalf("login %s %d", name, code)
	}
	c.token = login.GetSessionToken()
	var created pb.CreateCharacterResponse
	if code := c.call("CreateCharacter", &pb.CreateCharacterRequest{RequestId: "c-" + name, Name: char, ClassId: "qmj",
		Appearance: &pb.CharacterAppearance{PresetId: "default"}}, &created); code != http.StatusOK {
		t.Fatalf("create %s %d", name, code)
	}
	var sel pb.SelectCharacterResponse
	if code := c.call("SelectCharacter", &pb.SelectCharacterRequest{CharacterId: created.GetCharacter().GetCharacterId()}, &sel); code != http.StatusOK {
		t.Fatalf("select %s %d", name, code)
	}
	return sel.GetConnectionTicket()
}

// viewClient is one WebSocket player that keeps what it knows the way the
// web client's world store does: tick updates before the enter reply's
// snapshot are dropped; after it, entered adds and left removes.
type viewClient struct {
	wsConn
	snap  *pb.WorldSnapshot
	known map[uint64]bool
	moved map[uint64]bool
	in    chan frame
}

type frame struct {
	env *pb.Envelope
	err error
}

func dialView(t *testing.T, game, ticket string) *viewClient {
	t.Helper()
	c, _, err := websocket.Dial(context.Background(), "ws://"+game+gatewayPath,
		&websocket.DialOptions{HTTPHeader: http.Header{"Origin": {smokeOrigin}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	v := &viewClient{wsConn: wsConn{t: t, c: c}, known: map[uint64]bool{}, moved: map[uint64]bool{}}
	v.send(&pb.Envelope{ProtocolVersion: 2, Seq: 1, RequestId: "hs", Payload: &pb.Envelope_HandshakeRequest{
		HandshakeRequest: &pb.HandshakeRequest{ProtocolVersion: 2, ClientBuild: "smoke", ConnectionTicket: ticket}}})
	v.next(func(e *pb.Envelope) bool { return e.GetHandshakeResponse() != nil })
	v.send(&pb.Envelope{ProtocolVersion: 2, Seq: 2, RequestId: "enter", Payload: &pb.Envelope_EnterWorldRequest{
		EnterWorldRequest: &pb.EnterWorldRequest{}}})
	v.next(func(e *pb.Envelope) bool {
		if e.GetError() != nil {
			t.Fatalf("enter: %v", e.GetError())
		}
		v.apply(e)
		return v.snap != nil
	})
	v.read()
	return v
}

func (v *viewClient) apply(e *pb.Envelope) {
	if s := e.GetWorldSnapshot(); s != nil {
		v.snap, v.known = s, map[uint64]bool{}
		for _, a := range s.GetVisible() {
			v.known[a.GetRef().GetEntityId()] = true
		}
		return
	}
	u := e.GetWorldTickUpdate()
	if u == nil || v.snap == nil {
		return
	}
	for _, a := range u.GetEntered() {
		v.known[a.GetRef().GetEntityId()] = true
	}
	for _, l := range u.GetLeft() {
		delete(v.known, l.GetEntityId())
	}
	for _, m := range u.GetMoves() {
		v.moved[m.GetEntityId()] = true
	}
}

// read starts the background reader (a timed-out Read closes the
// connection, so reads never carry a deadline).
func (v *viewClient) read() {
	v.in = make(chan frame, 1024)
	go func() {
		defer close(v.in)
		for {
			_, b, err := v.c.Read(context.Background())
			if err != nil {
				v.in <- frame{err: err}
				return
			}
			var env pb.Envelope
			if err := proto.Unmarshal(b, &env); err != nil {
				v.in <- frame{err: err}
				return
			}
			v.in <- frame{env: &env}
		}
	}()
}

// drain applies every frame that arrives within d.
func (v *viewClient) drain(d time.Duration) {
	v.t.Helper()
	deadline := time.After(d)
	for {
		select {
		case <-deadline:
			return
		case f, ok := <-v.in:
			if !ok || f.err != nil {
				v.t.Fatalf("read: %v", f.err)
			}
			if n := f.env.GetDisconnectNotice(); n != nil {
				v.t.Fatalf("disconnected: %v", n)
			}
			v.apply(f.env)
		}
	}
}

func (v *viewClient) self() uint64 { return v.snap.GetSelf().GetEntityId() }

// Two players enter the assembled process one after the other next to
// the same spawn point: the later one knows the earlier one while it
// stands and gets its moves when it walks; the earlier one sees the later
// one enter (D12 play test, step 8: the later player saw only itself).
//
// One processor, like a small dev box: the map loop then runs the join
// tick's sync before the connection goroutine sends the join reply, so
// the first tick update reaches the client ahead of its snapshot and is
// dropped by it (the order the play test hit).
func TestP1LaterPlayerSeesEarlierOnDevStores(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	_, a, _, _ := startSmoke(t)
	base := "http://" + a.game.String()
	first := dialView(t, a.game.String(), viewAccount(t, &smokeClient{t: t, base: base}, "view01", "先到者"))
	// The skill area's buttons come from the enter reply (P1-A09): the
	// sword class at node 1 has its basic attack and first core skill.
	if self := first.snap.GetSelf(); len(self.GetSkills()) < 2 || len(self.GetEquippedSkillIds()) == 0 || self.GetBasicAttackSkillId() == "" {
		t.Fatalf("enter reply skills %v equipped %v basic %q", self.GetSkills(), self.GetEquippedSkillIds(), self.GetBasicAttackSkillId())
	}
	first.drain(300 * time.Millisecond)
	later := dialView(t, a.game.String(), viewAccount(t, &smokeClient{t: t, base: base}, "view02", "后到者"))
	later.drain(500 * time.Millisecond)
	first.drain(200 * time.Millisecond)
	if !later.known[first.self()] {
		t.Fatalf("the later player does not know the standing earlier player %d (snapshot visible %v)",
			first.self(), later.snap.GetVisible())
	}
	if !first.known[later.self()] {
		t.Fatalf("the earlier player does not know the later player %d", later.self())
	}
	start := first.snap.GetSelf().GetPosition()
	for i := uint64(0); i < 5; i++ {
		first.send(&pb.Envelope{ProtocolVersion: 2, Seq: 3 + i, Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{
			Seq: uint32(1 + i), Mode: &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 0}}, ReportedPosition: start}}})
	}
	later.drain(time.Second)
	if !later.known[first.self()] || !later.moved[first.self()] {
		t.Fatalf("the later player while the earlier one walks: known %v, moves %v", later.known[first.self()], later.moved[first.self()])
	}
}
