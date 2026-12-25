package announce

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

var t0 = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

// memStore is an in-memory Store.
type memStore struct {
	mu   sync.Mutex
	rows map[int64]Record
	fail error
}

func newMemStore() *memStore { return &memStore{rows: map[int64]Record{}} }

func (m *memStore) ListAnnouncements(context.Context) ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Record
	for _, r := range m.rows {
		out = append(out, r)
	}
	return out, nil
}

func (m *memStore) InsertAnnouncement(_ context.Context, r Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	m.rows[r.ID] = r
	return nil
}

func (m *memStore) UpdateAnnouncement(_ context.Context, r Record, prev int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	if m.rows[r.ID].Version != prev {
		return ErrVersionConflict
	}
	m.rows[r.ID] = r
	return nil
}

func cfgEntry(id string, prio int32, from, to time.Time) Entry {
	return Entry{ID: id, TitleKey: "loc.notice." + id + ".title", BodyKey: "loc.notice." + id + ".body", Priority: prio,
		PublishedAt: from, ExpiresAt: to}
}

func newBoard(t *testing.T, cfg []Entry) (*Board, *memStore, *clock.Fake) {
	t.Helper()
	st := newMemStore()
	clk := clock.NewFake(t0)
	b := NewBoard(cfg, st, id.NewSequence(100), clk)
	if err := b.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return b, st, clk
}

func ids(es []Entry) []string {
	out := make([]string, 0, len(es))
	for _, e := range es {
		out = append(out, e.ID)
	}
	return out
}

// Current lists configured and GM announcements whose start has come and
// whose expiry has not (absolute timestamps, the platform clock), by
// priority (high first), then publish time (new first).
func TestCurrentFiltersByAbsoluteTimeAndSorts(t *testing.T) {
	hour := time.Hour
	b, _, clk := newBoard(t, []Entry{
		cfgEntry("old", 5, t0.Add(-3*hour), time.Time{}),
		cfgEntry("future", 9, t0.Add(hour), time.Time{}),
		cfgEntry("expired", 9, t0.Add(-3*hour), t0.Add(-hour)),
		cfgEntry("new", 5, t0.Add(-hour), t0.Add(2*hour)),
	})
	if _, _, err := b.Put(context.Background(), "gm1", PutInput{Title: "维护", Body: "今晚维护", Priority: 7,
		StartsAt: t0.Add(-2 * hour)}); err != nil {
		t.Fatal(err)
	}
	if got := ids(b.Current()); !reflect.DeepEqual(got, []string{"100", "new", "old"}) {
		t.Errorf("current %v", got)
	}
	clk.Advance(90 * time.Minute) // future starts; nothing else changes
	if got := ids(b.Current()); !reflect.DeepEqual(got, []string{"future", "100", "new", "old"}) {
		t.Errorf("after start %v", got)
	}
	clk.Advance(time.Hour) // new expires (exactly at its expiry it is gone)
	if got := ids(b.Current()); !reflect.DeepEqual(got, []string{"future", "100", "old"}) {
		t.Errorf("after expiry %v", got)
	}
}

// A GM announcement goes out as text (title, body), never as keys.
func TestCurrentCarriesGMText(t *testing.T) {
	b, _, _ := newBoard(t, nil)
	rec, before, err := b.Put(context.Background(), "gm1", PutInput{Title: "标题", Body: "正文", Priority: 1, StartsAt: t0})
	if err != nil || before != nil {
		t.Fatalf("put %v before %v", err, before)
	}
	want := []Entry{{ID: "100", Title: "标题", Body: "正文", Priority: 1, PublishedAt: t0}}
	if got := b.Current(); !reflect.DeepEqual(got, want) {
		t.Errorf("current %+v", got)
	}
	if rec.Version != 1 || rec.CreatedBy != "gm1" || rec.UpdatedBy != "gm1" || !rec.CreatedAt.Equal(t0) {
		t.Errorf("record %+v", rec)
	}
}

// Editing needs the current version; a stale version changes nothing.
// The edit raises the version and records the editor; the previous
// content comes back for the audit.
func TestPutEditNeedsCurrentVersion(t *testing.T) {
	b, st, clk := newBoard(t, nil)
	ctx := context.Background()
	rec, _, err := b.Put(ctx, "gm1", PutInput{Title: "a", Body: "b", StartsAt: t0})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Put(ctx, "gm2", PutInput{ID: rec.ID, Title: "x", Body: "y", StartsAt: t0, ExpectedVersion: 2}); !errors.Is(err, ErrVersionConflict) {
		t.Errorf("stale version: %v", err)
	}
	clk.Advance(time.Minute)
	got, before, err := b.Put(ctx, "gm2", PutInput{ID: rec.ID, Title: "x", Body: "y", Priority: 3, StartsAt: t0, ExpectedVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	if before == nil || before.Title != "a" || got.Version != 2 || got.Title != "x" || got.UpdatedBy != "gm2" ||
		got.CreatedBy != "gm1" || !got.UpdatedAt.Equal(t0.Add(time.Minute)) {
		t.Errorf("edit %+v before %+v", got, before)
	}
	if st.rows[rec.ID].Title != "x" {
		t.Errorf("store %+v", st.rows[rec.ID])
	}
	if _, _, err := b.Put(ctx, "gm2", PutInput{ID: 999, Title: "x", Body: "y", StartsAt: t0, ExpectedVersion: 1}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
}

// Withdrawing hides the announcement from players and keeps the record; a
// withdrawn announcement cannot be edited; withdrawing again returns it
// unchanged.
func TestWithdrawHidesAndKeepsHistory(t *testing.T) {
	b, st, _ := newBoard(t, nil)
	ctx := context.Background()
	rec, _, _ := b.Put(ctx, "gm1", PutInput{Title: "a", Body: "b", StartsAt: t0})
	got, before, err := b.Withdraw(ctx, "gm2", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.WithdrawnAt.IsZero() || got.Version != 2 || before.Version != 1 || len(b.Current()) != 0 {
		t.Errorf("withdrawn %+v before %+v current %v", got, before, b.Current())
	}
	if _, ok := st.rows[rec.ID]; !ok || len(b.GMRecords()) != 1 {
		t.Error("withdrawn record not kept")
	}
	if _, _, err := b.Put(ctx, "gm1", PutInput{ID: rec.ID, Title: "x", Body: "y", StartsAt: t0, ExpectedVersion: 2}); !errors.Is(err, ErrWithdrawn) {
		t.Errorf("edit after withdraw: %v", err)
	}
	again, _, err := b.Withdraw(ctx, "gm2", rec.ID)
	if err != nil || again != got {
		t.Errorf("second withdraw %+v %v", again, err)
	}
	if _, _, err := b.Withdraw(ctx, "gm2", 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
}

// Input checks: title and body present and bounded, priority in range,
// a start time, expiry after start.
func TestPutValidation(t *testing.T) {
	b, st, _ := newBoard(t, nil)
	long := strings.Repeat("字", MaxTitleChars+1)
	cases := map[string]PutInput{
		"no title":        {Body: "b", StartsAt: t0},
		"no body":         {Title: "t", StartsAt: t0},
		"long title":      {Title: long, Body: "b", StartsAt: t0},
		"long body":       {Title: "t", Body: strings.Repeat("字", MaxBodyChars+1), StartsAt: t0},
		"negative prio":   {Title: "t", Body: "b", Priority: -1, StartsAt: t0},
		"huge prio":       {Title: "t", Body: "b", Priority: MaxPriority + 1, StartsAt: t0},
		"no start":        {Title: "t", Body: "b"},
		"expiry at start": {Title: "t", Body: "b", StartsAt: t0, ExpiresAt: t0},
	}
	for name, in := range cases {
		if _, _, err := b.Put(context.Background(), "gm", in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(st.rows) != 0 {
		t.Errorf("invalid input stored %d rows", len(st.rows))
	}
}

// A store failure leaves the board unchanged (the database is the fact).
func TestStoreFailureLeavesBoardUnchanged(t *testing.T) {
	b, st, _ := newBoard(t, nil)
	st.fail = errors.New("db down")
	if _, _, err := b.Put(context.Background(), "gm", PutInput{Title: "t", Body: "b", StartsAt: t0}); err == nil {
		t.Fatal("store failure swallowed")
	}
	if len(b.Current()) != 0 || len(b.GMRecords()) != 0 {
		t.Error("board changed without a stored row")
	}
}

// Load reads the GM announcements already stored.
func TestLoadReadsStoredRecords(t *testing.T) {
	st := newMemStore()
	st.rows[7] = Record{ID: 7, Title: "t", Body: "b", StartsAt: t0, Version: 1, CreatedBy: "gm", UpdatedBy: "gm"}
	b := NewBoard(nil, st, id.NewSequence(100), clock.NewFake(t0))
	if err := b.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := ids(b.Current()); !reflect.DeepEqual(got, []string{"7"}) {
		t.Errorf("current %v", got)
	}
}

type rowsSource struct{ rows []map[string]any }

func (rowsSource) Hash() string                              { return "h" }
func (rowsSource) Tables() []string                          { return []string{ConfigTable} }
func (s rowsSource) ActiveRows(string) []map[string]any      { return s.rows }
func (rowsSource) ParamSet(string) (gamedata.ParamSet, bool) { return gamedata.ParamSet{}, false }

// BindConfig reads liveops/announcement: keys, priority, and the window
// from effective_at and expires_at (null: no expiry).
func TestBindConfig(t *testing.T) {
	got, err := BindConfig(rowsSource{rows: []map[string]any{
		{"id": "n1", "title_key": "loc.n1.t", "body_key": "loc.n1.b", "priority": int64(3),
			"effective_at": "2026-12-26T00:00:00Z", "expires_at": "2026-12-27T00:00:00Z"},
		{"id": "n2", "title_key": "loc.n2.t", "body_key": "loc.n2.b", "priority": int64(0),
			"effective_at": "2026-12-25T00:00:00Z", "expires_at": nil},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{ID: "n1", TitleKey: "loc.n1.t", BodyKey: "loc.n1.b", Priority: 3, PublishedAt: time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC),
			ExpiresAt: time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)},
		{ID: "n2", TitleKey: "loc.n2.t", BodyKey: "loc.n2.b", PublishedAt: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries %+v", got)
	}
	if _, err := BindConfig(rowsSource{rows: []map[string]any{{"id": "x", "title_key": "a.b", "body_key": "a.c",
		"priority": int64(1), "effective_at": "not a time", "expires_at": nil}}}); err == nil {
		t.Error("bad time accepted")
	}
}
