package account_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-B16 on the real stores (15 §3.3; DEC-2026-159⑥⑦; BASE-B02).

const day = 24 * time.Hour

// deleter is one logged-in account with characters, for the deletion tests.
type deleter struct {
	s *stack
	p account.Principal
}

func newDeleter(t *testing.T, s *stack, name string) deleter {
	t.Helper()
	if err := s.register(t, name, "r-"+name, "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	return deleter{s: s, p: s.principal(t, s.loginOK(t, name).Session.Token)}
}

func (d deleter) create(t *testing.T, req, name string) account.Character {
	t.Helper()
	c, err := d.s.svc.CreateCharacter(context.Background(), d.p, account.CreateCharacterInput{RequestID: req, Name: name, ClassID: "qmj", PresetID: "default"})
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	return c
}

func (d deleter) reverify(char int64, password string) (account.IssuedReverify, error) {
	return d.s.svc.ReverifyIdentity(context.Background(), d.p, account.ReverifyInput{RequestID: fmt.Sprintf("rv-%d-%d", char, d.s.clk.Now().UnixNano()),
		Password: password, Purpose: account.ReverifyPurposeDelete, CharacterID: char, DeviceID: "dev", RemoteIP: "198.51.100.9"})
}

func (d deleter) token(t *testing.T, char int64) string {
	t.Helper()
	r, err := d.reverify(char, pw)
	if err != nil || r.Token == "" {
		t.Fatalf("reverify %d: %+v %v", char, r, err)
	}
	return r.Token
}

func (d deleter) del(req string, c account.Character, name, token string) (account.LifecycleView, error) {
	return d.s.svc.DeleteCharacter(context.Background(), d.p, account.DeleteInput{RequestID: req, CharacterID: c.ID, ConfirmName: name, ReverifyToken: token})
}

func (d deleter) mustDelete(t *testing.T, req string, c account.Character) account.LifecycleView {
	t.Helper()
	lv, err := d.del(req, c, c.DisplayName, d.token(t, c.ID))
	if err != nil {
		t.Fatalf("delete %s: %v", c.DisplayName, err)
	}
	return lv
}

func (d deleter) restore(req string, c account.Character) (account.LifecycleView, account.CharacterView, error) {
	return d.s.svc.RestoreCharacter(context.Background(), d.p, account.RestoreInput{RequestID: req, CharacterID: c.ID})
}

func (d deleter) lifecycle(t *testing.T, id int64) (account.LifecycleView, bool) {
	t.Helper()
	ls, err := d.s.svc.ListCharacterLifecycles(context.Background(), d.p)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range ls {
		if l.CharacterID == id {
			return l, true
		}
	}
	return account.LifecycleView{}, false
}

// Deleting needs the exact character name and a re-verification token
// bound to this session, this purpose and this character; either missing
// or wrong is refused and nothing changes (15 §3.3 first rule, ISS-209).
func TestDeleteNeedsNameAndReverification(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	d := newDeleter(t, s, "alice")
	a, b := d.create(t, "c1", "青云"), d.create(t, "c2", "紫霞")
	_, err := d.reverify(a.ID, "wrong-pass")
	wantCode(t, "wrong password", err, pb.ErrorCode_ERROR_CODE_AUTH_INVALID_CREDENTIALS)
	_, err = d.del("d1", a, a.DisplayName, "")
	wantCode(t, "no token", err, pb.ErrorCode_ERROR_CODE_AUTH_REVERIFY_REQUIRED)
	tok := d.token(t, a.ID)
	_, err = d.del("d1", a, "青雲", tok)
	wantCode(t, "wrong name", err, pb.ErrorCode_ERROR_CODE_CHARACTER_DELETE_NAME_MISMATCH)
	_, err = d.del("d2", b, b.DisplayName, tok)
	wantCode(t, "token of another character", err, pb.ErrorCode_ERROR_CODE_AUTH_REVERIFY_REQUIRED)
	if l, _ := d.lifecycle(t, b.ID); l.State != account.LifecycleActive {
		t.Errorf("b after a refused delete: %+v", l)
	}
	// A wrong name or a foreign character does not spend the token, but a
	// token is single-use: the other character's attempt took it.
	_, err = d.del("d1", a, a.DisplayName, tok)
	wantCode(t, "token already taken", err, pb.ErrorCode_ERROR_CODE_AUTH_REVERIFY_REQUIRED)
	tok = d.token(t, a.ID)
	s.clk.Advance(time.Duration(sessionParams.ReverifyTTLMs)*time.Millisecond + time.Second)
	_, err = d.del("d1", a, a.DisplayName, tok)
	wantCode(t, "expired token", err, pb.ErrorCode_ERROR_CODE_AUTH_REVERIFY_REQUIRED)
	tok = d.token(t, a.ID)
	if _, err := d.del("d1", a, a.DisplayName, tok); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if l, _ := d.lifecycle(t, a.ID); l.State != account.LifecyclePendingDelete {
		t.Errorf("a after delete: %+v", l)
	}
}

// A token from an older session (the account logged in again) is refused.
func TestReverifyTokenBoundToSession(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	d := newDeleter(t, s, "alice")
	a := d.create(t, "c1", "青云")
	tok := d.token(t, a.ID)
	d.p = s.principal(t, s.loginOK(t, "alice").Session.Token)
	_, err := d.del("d1", a, a.DisplayName, tok)
	wantCode(t, "token of the old session", err, pb.ErrorCode_ERROR_CODE_AUTH_REVERIFY_REQUIRED)
}

// After the delete the character is in its 7-day recycle period: it
// cannot be selected, its card shows the absolute purge time, its slot
// stays held (DEC-2026-159⑦), its assets are untouched; the same request
// returns the same answer without counting again.
func TestDeleteEntersRecyclePeriod(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	d := newDeleter(t, s, "alice")
	a := d.create(t, "c1", "青云")
	before := tableCounts(t, s)
	at := s.clk.Now()
	lv := d.mustDelete(t, "d1", a)
	if lv.State != account.LifecyclePendingDelete || !lv.PurgeAt.Equal(at.Add(7*day)) || !lv.DeletedAt.Equal(at) {
		t.Errorf("lifecycle %+v", lv)
	}
	if l, ok := d.lifecycle(t, a.ID); !ok || !l.PurgeAt.Equal(lv.PurgeAt) || l.NoSlot {
		t.Errorf("listed lifecycle %+v %v", l, ok)
	}
	if r, err := s.svc.ListCharacters(ctx, d.p); err != nil || len(r.Characters) != 1 || r.Characters[0].ID != a.ID {
		t.Errorf("roster keeps the recycling card: %+v %v", r.Characters, err)
	}
	_, err := s.svc.SelectCharacter(ctx, d.p, a.ID)
	wantCode(t, "select while recycling", err, pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE)
	_, err = s.svc.IssueTicket(ctx, d.p, a.ID)
	wantCode(t, "ticket while recycling", err, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND)
	again, err := d.del("d1", a, a.DisplayName, "")
	if err != nil || again.CharacterID != lv.CharacterID || again.State != lv.State || !again.PurgeAt.Equal(lv.PurgeAt) ||
		!again.DeletedAt.Equal(lv.DeletedAt) {
		t.Errorf("repeated request: %+v %v, want %+v", again, err, lv)
	}
	wantSameAssets(t, "delete", before, tableCounts(t, s), "character_deletions", "characters", "character_names", "containers", "wallets")
	b := d.create(t, "c2", "紫霞")
	if b.Slot == a.Slot {
		t.Errorf("new character took the recycling slot %d", b.Slot)
	}
	view, err := s.svc.GetDeleteView(ctx, d.p, b.ID)
	if err != nil || view.Quota.Used != 1 || view.Quota.Limit != 3 || view.Quota.WindowDays != 30 || view.RecycleDays != 7 || len(view.Blocks) != 0 {
		t.Errorf("view %+v %v", view, err)
	}
	_, err = d.del("d9", a, a.DisplayName, d.token(t, b.ID))
	wantCode(t, "delete twice", err, pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE)
}

// A restore inside the period brings the character back to its slot;
// it is not a creation; once the slot is not available the restore asks
// for a slot to be freed; after the period it is refused.
func TestRestore(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	d := newDeleter(t, s, "alice")
	a := d.create(t, "c1", "青云")
	created := s.events.count(account.EventCharacterCreated)
	_, _, err := d.restore("r0", a)
	wantCode(t, "restore an active character", err, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_PENDING_DELETE)
	d.mustDelete(t, "d1", a)
	s.clk.Advance(3 * day)
	lv, card, err := d.restore("r1", a)
	if err != nil || lv.State != account.LifecycleActive || card.ID != a.ID || card.Slot != a.Slot {
		t.Fatalf("restore %+v %+v %v", lv, card, err)
	}
	if again, _, err := d.restore("r1", a); err != nil || again.State != account.LifecycleActive {
		t.Errorf("repeated restore %+v %v", again, err)
	}
	if _, err := s.svc.SelectCharacter(ctx, d.p, a.ID); err != nil {
		t.Errorf("select after restore: %v", err)
	}
	if n := s.events.count(account.EventCharacterCreated); n != created {
		t.Errorf("restore emitted %d creation events", n-created)
	}
	// The slot is no longer available (the slot count shrank below it).
	d.mustDelete(t, "d2", a)
	if _, err := s.f.Pool.Exec(ctx, `UPDATE characters SET slot = $2 WHERE character_id = $1`, a.ID, charRules.SlotCount); err != nil {
		t.Fatal(err)
	}
	if l, _ := d.lifecycle(t, a.ID); !l.NoSlot {
		t.Errorf("lifecycle without a slot %+v", l)
	}
	_, _, err = d.restore("r2", a)
	wantCode(t, "no slot", err, pb.ErrorCode_ERROR_CODE_CHARACTER_RESTORE_NO_SLOT)
	if _, err := s.f.Pool.Exec(ctx, `UPDATE characters SET slot = $2 WHERE character_id = $1`, a.ID, a.Slot); err != nil {
		t.Fatal(err)
	}
	s.clk.Advance(7 * day)
	_, _, err = d.restore("r3", a)
	wantCode(t, "after the period", err, pb.ErrorCode_ERROR_CODE_CHARACTER_RESTORE_EXPIRED)
}

// An account starts at most 3 deletions in 30 days; restoring does not
// give one back; the fourth is refused until the oldest leaves the window.
func TestDeleteQuota(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	d := newDeleter(t, s, "alice")
	a := d.create(t, "c1", "青云")
	first := s.clk.Now()
	for i := range 3 {
		d.mustDelete(t, fmt.Sprintf("d%d", i), a)
		if _, _, err := d.restore(fmt.Sprintf("r%d", i), a); err != nil {
			t.Fatal(err)
		}
		s.clk.Advance(day)
	}
	view, err := s.svc.GetDeleteView(ctx, d.p, a.ID)
	if err != nil || view.Quota.Used != 3 || len(view.Blocks) != 1 || view.Blocks[0] != account.BlockQuota ||
		!view.Quota.NextAvailableAt.Equal(first.Add(30*day)) {
		t.Errorf("view %+v %v", view, err)
	}
	_, err = d.del("d3", a, a.DisplayName, d.token(t, a.ID))
	wantCode(t, "fourth", err, pb.ErrorCode_ERROR_CODE_CHARACTER_DELETE_QUOTA)
	s.clk.Advance(first.Add(30 * day).Sub(s.clk.Now()))
	d.mustDelete(t, "d4", a)
}

// An online character cannot be deleted; the view says why.
func TestDeleteOnlineBlocked(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	d := newDeleter(t, s, "alice")
	a := d.create(t, "c1", "青云")
	if ok, err := s.rs.AcquireLease(ctx, a.ID, d.p.AccountID, "gs1:c1:1", time.Minute); err != nil || !ok {
		t.Fatal(ok, err)
	}
	view, err := s.svc.GetDeleteView(ctx, d.p, a.ID)
	if err != nil || len(view.Blocks) != 1 || view.Blocks[0] != account.BlockOnline {
		t.Errorf("view %+v %v", view, err)
	}
	_, err = d.del("d1", a, a.DisplayName, d.token(t, a.ID))
	wantCode(t, "online", err, pb.ErrorCode_ERROR_CODE_CHARACTER_ONLINE)
}

// When the period ends the purge job makes the character PURGED: it leaves
// the roster, its name stays reserved for 30 days and is then released;
// instance, ledger and other rows stay by ID; no account-level content is
// written by any of the three paths (BASE-B02).
func TestPurgeAfterRecyclePeriod(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	d := newDeleter(t, s, "alice")
	a := d.create(t, "c1", "青云")
	before := tableCounts(t, s)
	d.mustDelete(t, "d1", a)
	s.clk.Advance(7*day - time.Second)
	if rep, err := s.svc.PurgeDue(ctx); err != nil || rep.Purged != 0 {
		t.Errorf("purge before the end %+v %v", rep, err)
	}
	s.clk.Advance(time.Second)
	purgedAt := s.clk.Now()
	if rep, err := s.svc.PurgeDue(ctx); err != nil || rep.Purged != 1 {
		t.Fatalf("purge %+v %v", rep, err)
	}
	if rep, err := s.svc.PurgeDue(ctx); err != nil || rep.Purged != 0 {
		t.Errorf("second sweep %+v %v", rep, err)
	}
	var life string
	var release time.Time
	if err := s.f.Pool.QueryRow(ctx, `SELECT c.lifecycle, n.release_at FROM characters c JOIN character_names n USING (character_id)
		WHERE c.character_id = $1`, a.ID).Scan(&life, &release); err != nil || life != account.LifecyclePurged || !release.Equal(purgedAt.Add(30*day)) {
		t.Errorf("purged row %s %v %v", life, release, err)
	}
	if _, ok := d.lifecycle(t, a.ID); ok {
		t.Error("purged character still listed")
	}
	if r, _ := s.svc.ListCharacters(ctx, d.p); len(r.Characters) != 0 {
		t.Errorf("roster %+v", r.Characters)
	}
	_, _, err := d.restore("r1", a)
	wantCode(t, "restore a purged character", err, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND)
	_, err = s.svc.CreateCharacter(ctx, d.p, account.CreateCharacterInput{RequestID: "c2", Name: "青云", ClassID: "qmj", PresetID: "default"})
	wantCode(t, "name still reserved", err, pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_TAKEN)
	after := tableCounts(t, s)
	wantSameAssets(t, "purge", before, after, "character_deletions", "characters", "character_names", "containers", "wallets")
	s.clk.Advance(30 * day)
	if rep, err := s.svc.PurgeDue(ctx); err != nil || rep.NamesReleased != 1 {
		t.Errorf("release %+v %v", rep, err)
	}
	if c := d.create(t, "c3", "青云"); c.Slot != a.Slot {
		t.Errorf("the freed slot %d was not reused (%d)", a.Slot, c.Slot)
	}
}

// tableCounts counts the rows of every table of the test schema.
func tableCounts(t *testing.T, s *stack) map[string]int64 {
	t.Helper()
	ctx := context.Background()
	rows, err := s.f.Pool.Query(ctx, `SELECT table_name FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	rows.Close()
	out := map[string]int64{}
	for _, n := range names {
		var c int64
		if err := s.f.Pool.QueryRow(ctx, `SELECT count(*) FROM "`+n+`"`).Scan(&c); err != nil {
			t.Fatal(err)
		}
		out[n] = c
	}
	return out
}

// wantSameAssets: apart from the lifecycle tables, no table gained or lost
// rows (no account-level grant, no asset moved or created; BASE-B02); the
// containers and wallets of the character are still there by ID.
func wantSameAssets(t *testing.T, what string, before, after map[string]int64, lifecycle ...string) {
	t.Helper()
	skip := map[string]bool{"schema_migrations": true}
	for _, n := range lifecycle[:3] {
		skip[n] = true
	}
	for n, c := range before {
		if !skip[n] && after[n] != c {
			t.Errorf("%s: %s rows %d → %d", what, n, c, after[n])
		}
	}
	for _, n := range lifecycle[3:] {
		if before[n] == 0 || after[n] != before[n] {
			t.Errorf("%s: %s rows %d → %d (kept by ID)", what, n, before[n], after[n])
		}
	}
}
