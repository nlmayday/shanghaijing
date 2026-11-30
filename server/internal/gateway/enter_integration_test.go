package gateway

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/authredis"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// storeSessions stands in for world.Service's Join and Leave until P1-A16
// lands (world.Service still answers ErrUnsupported): Join loads the saved
// state through the real port.StateStore inside the call, as S04 fixes,
// and Leave saves a final snapshot one second later, one step east.
type storeSessions struct {
	store port.StateStore
	last  port.CharacterState
}

func (s *storeSessions) Join(ctx context.Context, req port.JoinRequest) (port.JoinResult, error) {
	st, found, err := s.store.Load(ctx, req.Character)
	if err != nil {
		return port.JoinResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load: %v", err)
	}
	if !found {
		return port.JoinResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "no spawn in this double")
	}
	s.last = st
	var cds []*pb.CooldownEntry
	for _, cd := range st.Cooldowns {
		cds = append(cds, &pb.CooldownEntry{SkillId: cd.Key, ReadyAtUnixMs: cd.ExpiresUnixMs})
	}
	return port.JoinResult{Instance: port.MapInstanceID(st.Map + "#1"), Snapshot: &pb.WorldSnapshot{
		Reason: pb.SnapshotReason_SNAPSHOT_REASON_ENTER, MapId: string(st.Map),
		Self: &pb.SelfState{Name: req.Profile.Name, Position: &pb.Vec2{XMm: st.PosXMM, YMm: st.PosYMM}, Hp: st.HP, Mp: st.MP,
			Cooldowns: cds}}}, nil
}

func (s *storeSessions) Leave(ctx context.Context, _ port.CharacterID, _ port.ConnID, _ port.LeaveReason) (port.LeaveResult, error) {
	final := s.last
	final.PosXMM++
	final.SnapshotUnixMs += 1000
	applied, err := s.store.Save(ctx, final)
	return port.LeaveResult{Final: final, Saved: applied}, err
}

func (s *storeSessions) ForceLeave(ctx context.Context, c port.CharacterID, r port.LeaveReason) (port.LeaveResult, error) {
	return s.Leave(ctx, c, "", r)
}

// End to end on the dev stores: the lease is taken in Redis, the profile
// and the saved world state come from PostgreSQL, the snapshot carries
// them; closing saves the final snapshot and only then frees the lease.
// With the database down entering fails with UNAVAILABLE and the lease is
// released.
func TestEnterWorldOnDevStores(t *testing.T) {
	st := persisttest.New(t)
	ctx := context.Background()
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	db := accountdb.New(st.Pool)
	if err := db.CreateAccount(ctx, account.Account{ID: 7, AuthState: account.AuthAuthenticated, CreatedAt: at, UpdatedAt: at},
		account.Credential{ID: 1007, AccountID: 7, Method: account.MethodPwd, Identifier: "alice",
			SecretHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", CreatedAt: at, UpdatedAt: at}); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateCharacter(ctx, account.Character{ID: 701, AccountID: 7, ClassID: "qmj", DisplayName: "青云",
		Appearance: map[string]string{"preset_id": "p1"}, CreateRequestID: "r1", CreatedAt: at, UpdatedAt: at}, "青云"); err != nil {
		t.Fatal(err)
	}
	store := persist.NewWorldStateStore(st.Pool, clock.NewFake(at))
	if _, err := store.Save(ctx, port.CharacterState{Character: 701, Map: "w01", PosXMM: 4321, PosYMM: 1234, HP: 800, MP: 200,
		SnapshotUnixMs: at.UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	leases := authredis.New(st.Redis, st.Prefix, bind.AuthRate{})
	tickets := &fakeTickets{claims: map[string]account.TicketClaims{
		"good": {AccountID: 7, CharacterID: 701, SessionVersion: 2}, "good2": {AccountID: 7, CharacterID: 701, SessionVersion: 2}}}
	g, err := New(Config{AllowedOrigins: []string{testOrigin}, Net: testNet, SendQueue: 8, WriteTimeout: 2 * time.Second,
		CorrectionThreshold: testCorrection, AntiCheat: testAntiCheat, NodeID: "node-1"},
		Deps{Tickets: tickets, Router: newFakeRouter(), Sessions: &storeSessions{store: store}, Leases: leases, Characters: db,
			Telemetry: telemetry.Nop{}, Clock: clock.NewFake(at), Log: log.New(io.Discard, slog.LevelError)})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	f := &fixture{g: g, addr: strings.TrimPrefix(srv.URL, "http://")}

	c, id := f.handshaken(t, "good")
	c.sendEnvelope(enterEnv(2))
	snap := c.readEnvelope().GetWorldSnapshot()
	if snap.GetMapId() != "w01" || snap.GetSelf().GetPosition().GetXMm() != 4321 || snap.GetSelf().GetHp() != 800 ||
		snap.GetSelf().GetName() != "青云" {
		t.Fatalf("snapshot %v", snap)
	}
	if h, held, err := leases.CharacterLease(ctx, 701); err != nil || !held || h != "node-1:"+id+":2" {
		t.Fatalf("lease %q %v %v", h, held, err)
	}
	_ = c.nc.Close()
	waitFor(t, func() bool { _, held, _ := leases.CharacterLease(ctx, 701); return !held })
	if got, _, err := store.Load(ctx, 701); err != nil || got.PosXMM != 4322 {
		t.Errorf("final snapshot %+v %v", got, err)
	}

	st.Pool.Close() // database down
	c2, _ := f.handshaken(t, "good2")
	c2.sendEnvelope(enterEnv(2))
	if e := c2.readEnvelope(); e.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("enter with the database down: %v", e)
	}
	if _, held, _ := leases.CharacterLease(ctx, 701); held {
		t.Error("lease kept after a failed enter")
	}
}
