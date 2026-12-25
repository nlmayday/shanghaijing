package announcedb

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

var t0 = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func record(id int64) announce.Record {
	return announce.Record{ID: id, Title: "维护", Body: "今晚维护", Priority: 5, StartsAt: t0, ExpiresAt: t0.Add(time.Hour),
		Version: 1, CreatedBy: "gm1", UpdatedBy: "gm1", CreatedAt: t0, UpdatedAt: t0}
}

// P2-B18: insert, list and update round-trip every field (absolute times,
// optional expiry and withdrawal); an update with a stale previous version
// changes nothing and reports ErrVersionConflict.
func TestStoreRoundTrip(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	s := New(f.Pool)
	ctx := context.Background()
	a, b := record(1), record(2)
	b.ExpiresAt = time.Time{}
	for _, r := range []announce.Record{a, b} {
		if err := s.InsertAnnouncement(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.ListAnnouncements(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []announce.Record{a, b}) {
		t.Errorf("list %+v", got)
	}
	edit := a
	edit.Title, edit.Version, edit.UpdatedBy, edit.UpdatedAt, edit.WithdrawnAt = "x", 2, "gm2", t0.Add(time.Minute), t0.Add(time.Minute)
	if err := s.UpdateAnnouncement(ctx, edit, 1); err != nil {
		t.Fatal(err)
	}
	stale := b
	stale.Title, stale.Version = "y", 3
	if err := s.UpdateAnnouncement(ctx, stale, 2); !errors.Is(err, announce.ErrVersionConflict) {
		t.Errorf("stale update: %v", err)
	}
	got, _ = s.ListAnnouncements(ctx)
	if !reflect.DeepEqual(got, []announce.Record{edit, b}) {
		t.Errorf("after update %+v", got)
	}
}
