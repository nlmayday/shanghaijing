package account_test

import (
	"context"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// On the real stores: the roster reads the last map from the world-state
// snapshot and the online flag from the Redis lease; selection yields a
// ticket the gateway can redeem for that character only.
func TestRosterAndSelectOnStores(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	for _, n := range []string{"alice", "bobby"} {
		if err := s.register(t, n, "r-"+n, "198.51.100.1"); err != nil {
			t.Fatal(err)
		}
	}
	alice := s.principal(t, s.loginOK(t, "alice").Session.Token)
	bob := s.principal(t, s.loginOK(t, "bobby").Session.Token)
	c, err := s.svc.CreateCharacter(ctx, alice, account.CreateCharacterInput{RequestID: "r1", Name: "青云", ClassID: "qmj", PresetID: "default"})
	if err != nil {
		t.Fatal(err)
	}
	now := s.clk.Now()
	if _, err := s.f.Pool.Exec(ctx, `INSERT INTO character_world_state (character_id, map_id, pos_x_mm, pos_y_mm, hp, mp, snapshot_at, updated_at)
		VALUES ($1, 'w01', 1000, 2000, 10, 10, $2, $2)`, c.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.f.Pool.Exec(ctx, `UPDATE characters SET last_login_at = $2 WHERE character_id = $1`, c.ID, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, err := s.svc.ListCharacters(ctx, alice)
	if err != nil || len(r.Characters) != 1 {
		t.Fatalf("roster %+v %v", r, err)
	}
	v := r.Characters[0]
	if v.LastMapID != "w01" || v.LastLoginAt == nil || !v.LastLoginAt.Equal(now.Add(-time.Hour)) || v.RealmNode != 1 || v.Online {
		t.Errorf("card %+v", v)
	}
	// P2-B09b (ISS-308): the card shows the stored realm node.
	if _, err := s.f.Pool.Exec(ctx, `INSERT INTO character_progress (character_id, realm_node, cultivation, updated_at)
		VALUES ($1, 5, 0, $2)`, c.ID, now); err != nil {
		t.Fatal(err)
	}
	if r, err := s.svc.ListCharacters(ctx, alice); err != nil || len(r.Characters) != 1 || r.Characters[0].RealmNode != 5 {
		t.Errorf("roster after the breakthrough %+v %v", r, err)
	}
	if r, _ := s.svc.ListCharacters(ctx, bob); len(r.Characters) != 0 {
		t.Errorf("bob sees %+v", r.Characters)
	}
	tk, err := s.svc.SelectCharacter(ctx, alice, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := s.svc.RedeemTicket(ctx, tk.Ticket)
	if err != nil || claims.CharacterID != c.ID || claims.AccountID != alice.AccountID {
		t.Errorf("claims %+v %v", claims, err)
	}
	_, err = s.svc.SelectCharacter(ctx, bob, c.ID)
	wantCode(t, "bob selects alice's", err, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND)

	lease := account.Lease{Node: "n1", Conn: "c1", SessionVersion: alice.SessionVersion + 5}.String()
	if err := s.f.Redis.Set(ctx, s.f.Key("lease", "char", itoa(c.ID)), lease, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.svc.ListCharacters(ctx, alice); !r.Characters[0].Online {
		t.Error("online flag")
	}
	_, err = s.svc.SelectCharacter(ctx, alice, c.ID)
	// Not this session's lease and nothing on this node ends it (P1-B10).
	wantCode(t, "leased by another session", err, pb.ErrorCode_ERROR_CODE_AUTH_CHARACTER_SETTLING)
}
