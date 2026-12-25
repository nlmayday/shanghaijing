package announce

import (
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// ConfigTable holds the configured announcements (field names are drafts,
// ISS-341). Their window is the object's effective_at and expires_at.
const ConfigTable = "liveops/announcement"

// BindConfig reads the active rows of liveops/announcement.
func BindConfig(src bind.Source) ([]Entry, error) {
	rows := src.ActiveRows(ConfigTable)
	out := make([]Entry, 0, len(rows))
	for _, row := range rows {
		e, err := configEntry(row)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

func configEntry(row map[string]any) (Entry, error) {
	var e Entry
	e.ID, _ = row["id"].(string)
	e.TitleKey, _ = row["title_key"].(string)
	e.BodyKey, _ = row["body_key"].(string)
	if e.ID == "" || e.TitleKey == "" || e.BodyKey == "" {
		return Entry{}, fmt.Errorf("announce: %s row %q lacks id, title_key or body_key", ConfigTable, e.ID)
	}
	prio, ok := row["priority"].(int64)
	if !ok || prio < 0 || prio > MaxPriority {
		return Entry{}, fmt.Errorf("announce: %s row %s: priority %v", ConfigTable, e.ID, row["priority"])
	}
	e.Priority = int32(prio)
	var err error
	if e.PublishedAt, err = timeField(row, "effective_at", e.ID); err != nil {
		return Entry{}, err
	}
	if row["expires_at"] != nil {
		if e.ExpiresAt, err = timeField(row, "expires_at", e.ID); err != nil {
			return Entry{}, err
		}
	}
	return e, nil
}

func timeField(row map[string]any, k, id string) (time.Time, error) {
	s, _ := row[k].(string)
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("announce: %s row %s: %s %q: %w", ConfigTable, id, k, s, err)
	}
	return t.UTC(), nil
}
