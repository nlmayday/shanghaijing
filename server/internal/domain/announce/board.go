// Package announce keeps the login page's announcements (P2-B18;
// docs/tasks/UI_QUALITY_BAR.md login row): configured ones
// (liveops/announcement, copy keys) merged with GM ones (table
// announcements, plain text). Players see those whose start has come and
// whose expiry has not, by absolute timestamps from the platform clock.
//
// GM writes go to the database first; the in-memory board changes only
// after the store accepted them, so the database stays the fact. The board
// is loaded once at start and serves reads from memory: one game server
// process per server in P2 (a second process would not see the first one's
// writes until restart, ISS-341).
package announce

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// Engineering bounds of GM input (abuse guards, not gameplay values).
const (
	MaxTitleChars = 64
	MaxBodyChars  = 2000
	MaxPriority   = 1_000_000 // same bound as liveops/announcement priority
)

// Errors of GM writes.
var (
	ErrInvalid         = errors.New("announce: invalid announcement")
	ErrNotFound        = errors.New("announce: no such GM announcement")
	ErrVersionConflict = errors.New("announce: version is not the current one")
	ErrWithdrawn       = errors.New("announce: announcement is withdrawn")
)

// Entry is one announcement as players see it. Configured entries carry
// keys, GM entries text. A zero ExpiresAt never expires.
type Entry struct {
	ID          string
	TitleKey    string
	Title       string
	BodyKey     string
	Body        string
	Priority    int32
	PublishedAt time.Time
	ExpiresAt   time.Time
}

func (e Entry) liveAt(now time.Time) bool {
	return !now.Before(e.PublishedAt) && (e.ExpiresAt.IsZero() || now.Before(e.ExpiresAt))
}

// Record is one GM announcement row. A zero ExpiresAt never expires; a
// non-zero WithdrawnAt is withdrawn.
type Record struct {
	ID          int64
	Title       string
	Body        string
	Priority    int32
	StartsAt    time.Time
	ExpiresAt   time.Time
	Version     int64
	WithdrawnAt time.Time
	CreatedBy   string
	UpdatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (r Record) entry() Entry {
	return Entry{ID: strconv.FormatInt(r.ID, 10), Title: r.Title, Body: r.Body, Priority: r.Priority,
		PublishedAt: r.StartsAt, ExpiresAt: r.ExpiresAt}
}

// PutInput creates (ID 0) or edits a GM announcement; an edit must name
// the current version.
type PutInput struct {
	ID              int64
	Title           string
	Body            string
	Priority        int32
	StartsAt        time.Time
	ExpiresAt       time.Time
	ExpectedVersion int64
}

func (in PutInput) check() error {
	switch {
	case in.Title == "" || utf8.RuneCountInString(in.Title) > MaxTitleChars:
		return fmt.Errorf("%w: title must be 1..%d characters", ErrInvalid, MaxTitleChars)
	case in.Body == "" || utf8.RuneCountInString(in.Body) > MaxBodyChars:
		return fmt.Errorf("%w: body must be 1..%d characters", ErrInvalid, MaxBodyChars)
	case in.Priority < 0 || in.Priority > MaxPriority:
		return fmt.Errorf("%w: priority must be 0..%d", ErrInvalid, MaxPriority)
	case in.StartsAt.IsZero():
		return fmt.Errorf("%w: start time is required", ErrInvalid)
	case !in.ExpiresAt.IsZero() && !in.ExpiresAt.After(in.StartsAt):
		return fmt.Errorf("%w: expiry must be after the start", ErrInvalid)
	case in.ID < 0:
		return fmt.Errorf("%w: bad announcement id", ErrInvalid)
	}
	return nil
}

// Store persists GM announcements (persist/announcedb).
type Store interface {
	ListAnnouncements(ctx context.Context) ([]Record, error)
	InsertAnnouncement(ctx context.Context, r Record) error
	// UpdateAnnouncement replaces the row when its stored version is prev;
	// otherwise ErrVersionConflict and nothing changes.
	UpdateAnnouncement(ctx context.Context, r Record, prev int64) error
}

// Board serves current announcements and applies GM writes.
type Board struct {
	config []Entry
	store  Store
	ids    id.Generator
	clk    clock.Clock

	mu sync.RWMutex
	gm map[int64]Record
	// wmu serialises writes so the version check and the store call see
	// the same record.
	wmu sync.Mutex
}

// NewBoard builds a board; Load reads the stored GM announcements.
func NewBoard(config []Entry, store Store, ids id.Generator, clk clock.Clock) *Board {
	return &Board{config: append([]Entry(nil), config...), store: store, ids: ids, clk: clk, gm: map[int64]Record{}}
}

// Load reads every stored GM announcement.
func (b *Board) Load(ctx context.Context) error {
	recs, err := b.store.ListAnnouncements(ctx)
	if err != nil {
		return fmt.Errorf("announce: load: %w", err)
	}
	gm := make(map[int64]Record, len(recs))
	for _, r := range recs {
		gm[r.ID] = r
	}
	b.mu.Lock()
	b.gm = gm
	b.mu.Unlock()
	return nil
}

// Current lists the announcements live now: priority high first, then
// publish time new first, then ID.
func (b *Board) Current() []Entry {
	now := b.clk.Now()
	var out []Entry
	for _, e := range b.config {
		if e.liveAt(now) {
			out = append(out, e)
		}
	}
	b.mu.RLock()
	for _, r := range b.gm {
		if r.WithdrawnAt.IsZero() && r.entry().liveAt(now) {
			out = append(out, r.entry())
		}
	}
	b.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		a, c := out[i], out[j]
		if a.Priority != c.Priority {
			return a.Priority > c.Priority
		}
		if !a.PublishedAt.Equal(c.PublishedAt) {
			return a.PublishedAt.After(c.PublishedAt)
		}
		return a.ID < c.ID
	})
	return out
}

// GMRecords lists every GM announcement, withdrawn ones included, newest ID
// first.
func (b *Board) GMRecords() []Record {
	b.mu.RLock()
	out := make([]Record, 0, len(b.gm))
	for _, r := range b.gm {
		out = append(out, r)
	}
	b.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out
}

func (b *Board) record(id int64) (Record, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	r, ok := b.gm[id]
	return r, ok
}

func (b *Board) remember(r Record) {
	b.mu.Lock()
	b.gm[r.ID] = r
	b.mu.Unlock()
}

// Put creates or edits a GM announcement. It returns the stored record and,
// for an edit, the record before.
func (b *Board) Put(ctx context.Context, operator string, in PutInput) (Record, *Record, error) {
	if err := in.check(); err != nil {
		return Record{}, nil, err
	}
	b.wmu.Lock()
	defer b.wmu.Unlock()
	now := b.clk.Now()
	if in.ID == 0 {
		r := Record{ID: int64(b.ids.Next()), Title: in.Title, Body: in.Body, Priority: in.Priority, StartsAt: in.StartsAt,
			ExpiresAt: in.ExpiresAt, Version: 1, CreatedBy: operator, UpdatedBy: operator, CreatedAt: now, UpdatedAt: now}
		if err := b.store.InsertAnnouncement(ctx, r); err != nil {
			return Record{}, nil, fmt.Errorf("announce: insert: %w", err)
		}
		b.remember(r)
		return r, nil, nil
	}
	old, ok := b.record(in.ID)
	switch {
	case !ok:
		return Record{}, nil, ErrNotFound
	case !old.WithdrawnAt.IsZero():
		return Record{}, nil, ErrWithdrawn
	case in.ExpectedVersion != old.Version:
		return Record{}, nil, ErrVersionConflict
	}
	r := old
	r.Title, r.Body, r.Priority, r.StartsAt, r.ExpiresAt = in.Title, in.Body, in.Priority, in.StartsAt, in.ExpiresAt
	r.Version, r.UpdatedBy, r.UpdatedAt = old.Version+1, operator, now
	if err := b.store.UpdateAnnouncement(ctx, r, old.Version); err != nil {
		return Record{}, nil, fmt.Errorf("announce: update: %w", err)
	}
	b.remember(r)
	return r, &old, nil
}

// Withdraw hides a GM announcement from players and keeps the record. It
// returns the record after and before; withdrawing again returns the
// withdrawn record unchanged (both the same).
func (b *Board) Withdraw(ctx context.Context, operator string, id int64) (Record, Record, error) {
	b.wmu.Lock()
	defer b.wmu.Unlock()
	old, ok := b.record(id)
	if !ok {
		return Record{}, Record{}, ErrNotFound
	}
	if !old.WithdrawnAt.IsZero() {
		return old, old, nil
	}
	now := b.clk.Now()
	r := old
	r.WithdrawnAt, r.Version, r.UpdatedBy, r.UpdatedAt = now, old.Version+1, operator, now
	if err := b.store.UpdateAnnouncement(ctx, r, old.Version); err != nil {
		return Record{}, Record{}, fmt.Errorf("announce: withdraw: %w", err)
	}
	b.remember(r)
	return r, old, nil
}
