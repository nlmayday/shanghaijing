package telemetry

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
)

// line is one written event: the envelope fields of 06_data/03 §2 in
// snake_case, occurred_at first so lines sort by time as text.
type line struct {
	OccurredAt    string         `json:"occurred_at_utc"`
	EventID       string         `json:"event_id"`
	EventName     string         `json:"event_name"`
	SchemaVersion int            `json:"schema_version"`
	EventType     string         `json:"event_type"`
	Environment   string         `json:"environment"`
	ServerID      string         `json:"server_id"`
	RegionID      string         `json:"region_id"`
	BuildVersion  string         `json:"build_version"`
	ConfigHash    string         `json:"config_hash"`
	IngestedAt    string         `json:"ingested_at_utc"`
	ServerTick    uint64         `json:"server_tick,omitempty"`
	AccountAnonID string         `json:"account_anon_id,omitempty"`
	CharacterID   string         `json:"stable_character_id,omitempty"`
	SessionID     string         `json:"session_id,omitempty"`
	RequestID     string         `json:"request_id,omitempty"`
	RootEventID   string         `json:"root_event_id"`
	Platform      string         `json:"platform,omitempty"`
	DeviceTier    string         `json:"device_tier,omitempty"`
	InputType     string         `json:"input_type,omitempty"`
	TestMarked    bool           `json:"test_marked,omitempty"`
	Fields        map[string]any `json:"fields"`
}

func encodeLine(e *Envelope) ([]byte, error) {
	ev := &e.Event
	l := line{
		OccurredAt: utcMillis(ev.OccurredUnixMs), EventID: e.EventID, EventName: ev.Name, SchemaVersion: e.SchemaVersion,
		EventType: e.EventType, Environment: e.Environment, ServerID: e.ServerID, RegionID: e.RegionID,
		BuildVersion: e.Build, ConfigHash: e.ConfigHash, IngestedAt: utcMillis(e.IngestedUnixMs), ServerTick: ev.ServerTick,
		AccountAnonID: e.AccountAnonID, SessionID: ev.SessionID, RequestID: ev.RequestID, RootEventID: e.RootEventID,
		Platform: ev.Platform, DeviceTier: ev.DeviceTier, InputType: ev.InputType, TestMarked: ev.TestMarked,
		Fields: make(map[string]any, len(ev.Fields)),
	}
	if ev.Character != 0 {
		l.CharacterID = strconv.FormatInt(ev.Character, 10)
	}
	for _, f := range ev.Fields {
		switch f.Kind {
		case KindString:
			l.Fields[f.Key] = f.Str
		case KindInt:
			l.Fields[f.Key] = f.Int
		case KindBool:
			l.Fields[f.Key] = f.Bool
		case KindFloat:
			l.Fields[f.Key] = f.Num
		}
	}
	b, err := json.Marshal(l)
	if err != nil {
		return nil, fmt.Errorf("telemetry: encode %s: %w", ev.Name, err)
	}
	return append(b, '\n'), nil
}

// diskWriter appends lines to <dir>/<UTC date>/<event name>.jsonl. Only the
// sink goroutine uses it. Each file gets one write per batch, so a write
// that returned is in the kernel and survives the process being killed.
type diskWriter struct {
	dir   string
	open  func(path string) (io.WriteCloser, error)
	day   string
	files map[string]io.WriteCloser
}

func newDiskWriter(dir string, open func(string) (io.WriteCloser, error)) *diskWriter {
	return &diskWriter{dir: dir, open: open, files: map[string]io.WriteCloser{}}
}

func openAppend(path string) (io.WriteCloser, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
}

// write writes the batch and returns one error per envelope.
func (w *diskWriter) write(envs []*Envelope) []error {
	errs := make([]error, len(envs))
	groups := map[string][]int{}
	bufs := map[string][]byte{}
	order := []string{}
	for i, e := range envs {
		b, err := encodeLine(e)
		if err != nil {
			errs[i] = err
			continue
		}
		p := filepath.Join(w.dir, e.Event.dayKey(), e.Event.Name+".jsonl")
		if _, ok := groups[p]; !ok {
			order = append(order, p)
		}
		groups[p] = append(groups[p], i)
		bufs[p] = append(bufs[p], b...)
	}
	for _, p := range order {
		err := w.writeFile(p, bufs[p])
		for _, i := range groups[p] {
			errs[i] = err
		}
	}
	return errs
}

func (w *diskWriter) writeFile(path string, b []byte) error {
	day := filepath.Base(filepath.Dir(path))
	if day != w.day {
		w.rotate(day)
	}
	f, ok := w.files[path]
	if !ok {
		var err error
		if f, err = w.open(path); err != nil {
			return fmt.Errorf("telemetry: open %s: %w", path, err)
		}
		w.files[path] = f
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		delete(w.files, path)
		return fmt.Errorf("telemetry: write %s: %w", path, err)
	}
	return nil
}

// rotate closes the files of other days when a new day starts.
func (w *diskWriter) rotate(day string) {
	if day < w.day {
		return // a late event of an earlier day: keep the current day's files
	}
	w.day = day
	for p, f := range w.files {
		if filepath.Base(filepath.Dir(p)) != day {
			_ = f.Close()
			delete(w.files, p)
		}
	}
}

func (w *diskWriter) closeAll() error {
	var errs []error
	for p, f := range w.files {
		errs = append(errs, f.Close())
		delete(w.files, p)
	}
	return errors.Join(errs...)
}

func (e *Event) dayKey() string { return utcMillis(e.OccurredUnixMs)[:10] }

func logAttr(k, v string) slog.Attr { return slog.String(k, v) }
