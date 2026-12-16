package account

import (
	"context"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// The roster lists class, realm node, last map and last login of the
// session's own characters only, with slot count and open classes.
func TestListCharacters(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	mine, err := create(h, alicePrincipal, "青云", "qmj")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := create(h, Principal{AccountID: 2}, "白鹤", "qmj"); err != nil {
		t.Fatal(err)
	}
	login := t0.Add(time.Hour)
	c := h.chars.chars[mine.ID]
	c.LastLoginAt, c.LastMapID = &login, "w01"
	h.chars.chars[mine.ID] = c
	r, err := h.svc.ListCharacters(ctx, alicePrincipal)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Characters) != 1 || r.SlotCount != 4 || len(r.OpenClasses) != 1 || r.OpenClasses[0] != "qmj" {
		t.Fatalf("roster %+v", r)
	}
	v := r.Characters[0]
	if v.ID != mine.ID || v.ClassID != "qmj" || v.RealmNode != 1 || v.LastMapID != "w01" || !v.LastLoginAt.Equal(login) || v.Online {
		t.Errorf("card %+v", v)
	}
	h.leases.held[mine.ID] = Lease{Node: "n1", Conn: "c1", SessionVersion: 0}.String()
	r, _ = h.svc.ListCharacters(ctx, alicePrincipal)
	if !r.Characters[0].Online {
		t.Error("online flag not set")
	}
}

// P2-B09b (ISS-308): the card shows the character's stored realm node; a
// character without progress yet shows the first node.
func TestListCharactersRealNode(t *testing.T) {
	h := newHarness(t)
	grown, err := create(h, alicePrincipal, "青云", "qmj")
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := create(h, alicePrincipal, "白鹤", "qmj")
	if err != nil {
		t.Fatal(err)
	}
	c := h.chars.chars[grown.ID]
	c.RealmNode = 5
	h.chars.chars[grown.ID] = c
	r, err := h.svc.ListCharacters(context.Background(), alicePrincipal)
	if err != nil || len(r.Characters) != 2 {
		t.Fatalf("roster %+v %v", r, err)
	}
	for _, v := range r.Characters {
		want := map[int64]int{grown.ID: 5, fresh.ID: 1}[v.ID]
		if v.RealmNode != want {
			t.Errorf("character %d realm node %d, want %d", v.ID, v.RealmNode, want)
		}
	}
}

// A character that never entered the world has no world-state row; its
// card shows the new-character spawn map (account.proto last_map_id: 新角色为
// 出生地图), not an empty string. A character with a saved map keeps it.
func TestListCharactersNeverEnteredShowsSpawnMap(t *testing.T) {
	h := newHarness(t)
	fresh, err := create(h, alicePrincipal, "青云", "qmj")
	if err != nil {
		t.Fatal(err)
	}
	moved, err := create(h, alicePrincipal, "白鹤", "qmj")
	if err != nil {
		t.Fatal(err)
	}
	c := h.chars.chars[moved.ID]
	c.LastMapID = "w02"
	h.chars.chars[moved.ID] = c
	r, err := h.svc.ListCharacters(context.Background(), alicePrincipal)
	if err != nil || len(r.Characters) != 2 {
		t.Fatalf("roster %+v %v", r, err)
	}
	for _, v := range r.Characters {
		want := map[int64]string{fresh.ID: "w01", moved.ID: "w02"}[v.ID]
		if v.LastMapID != want {
			t.Errorf("character %d last map %q, want %q", v.ID, v.LastMapID, want)
		}
	}
}

// The create response's card also shows the spawn map, first call and
// idempotent replay alike.
func TestCreateCharacterShowsSpawnMap(t *testing.T) {
	h := newHarness(t)
	in := CreateCharacterInput{RequestID: "req-spawn-map", Name: "青云", ClassID: "qmj", PresetID: "default"}
	first, err := h.svc.CreateCharacter(context.Background(), alicePrincipal, in)
	if err != nil {
		t.Fatal(err)
	}
	again, err := h.svc.CreateCharacter(context.Background(), alicePrincipal, in)
	if err != nil {
		t.Fatal(err)
	}
	if first.LastMapID != "w01" || again.LastMapID != "w01" {
		t.Errorf("last map first %q replay %q, want w01", first.LastMapID, again.LastMapID)
	}
}

// Selecting: own character gets a ticket; someone else's is not found.
func TestSelectCharacter(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	mine, _ := create(h, alicePrincipal, "青云", "qmj")
	theirs, _ := create(h, Principal{AccountID: 2}, "白鹤", "qmj")
	if tk, err := h.svc.SelectCharacter(ctx, alicePrincipal, mine.ID); err != nil || tk.Ticket == "" {
		t.Errorf("select own: %+v %v", tk, err)
	}
	_, err := h.svc.SelectCharacter(ctx, alicePrincipal, theirs.ID)
	wantErr(t, "other account", err, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND)
	_, err = h.svc.SelectCharacter(ctx, alicePrincipal, 999)
	wantErr(t, "missing", err, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND)

	// Leased characters: TestSelectWhileLeased (P1-B10).
}

func TestParseLease(t *testing.T) {
	l, err := ParseLease("node-1:conn:9:12")
	if err != nil || l.Node != "node-1" || l.Conn != "conn:9" || l.SessionVersion != 12 {
		t.Errorf("%+v %v", l, err)
	}
	for _, bad := range []string{"", "x", "a:b", ":b:1", "a::1", "a:b:x"} {
		if _, err := ParseLease(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	if s := (Lease{Node: "n", Conn: "c", SessionVersion: 2}).String(); s != "n:c:2" {
		t.Errorf("format %q", s)
	}
}
