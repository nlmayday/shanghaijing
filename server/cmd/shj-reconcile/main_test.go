package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

func TestParseWindow(t *testing.T) {
	for _, c := range []struct {
		since, until string
		want         Window
		bad          bool
	}{
		{"", "", Window{Until: asOf}, false},
		{"24h", "", Window{Since: asOf.Add(-24 * time.Hour), Until: asOf}, false},
		{"2026-12-01T00:00:00Z", "2026-12-02T00:00:00Z",
			Window{Since: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Until: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}, false},
		{"-1h", "", Window{}, true},
		{"2026-12-31T00:00:00Z", "", Window{}, true},
		{"", "yesterday", Window{}, true},
	} {
		got, err := parseWindow(c.since, c.until, asOf)
		if (err != nil) != c.bad {
			t.Errorf("parseWindow(%q, %q) error %v, want bad=%v", c.since, c.until, err, c.bad)
			continue
		}
		if !c.bad && got != c.want {
			t.Errorf("parseWindow(%q, %q) = %+v, want %+v", c.since, c.until, got, c.want)
		}
	}
}

func TestUsageExitsTwo(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runMain([]string{"-since", "nope"}, clock.NewFake(asOf), &out, &errb); code != exitUsage {
		t.Fatalf("exit %d, want %d (%s)", code, exitUsage, errb.String())
	}
}

// A run that cannot read the database fails (exit 1) and leaves an alert
// line in the alert log.
func TestFailedRunWritesAlert(t *testing.T) {
	t.Setenv(persist.EnvDatabaseURL, "")
	dir := t.TempDir()
	alerts := filepath.Join(dir, "alerts.log")
	var out, errb bytes.Buffer
	code := runMain([]string{"-config", "../../../data/config", "-alert-log", alerts, "-out", filepath.Join(dir, "r.md")},
		clock.NewFake(asOf), &out, &errb)
	if code != exitBlocked {
		t.Fatalf("exit %d, want %d (%s)", code, exitBlocked, errb.String())
	}
	raw, err := os.ReadFile(alerts)
	if err != nil {
		t.Fatal(err)
	}
	var a Alert
	if err := json.Unmarshal(bytes.TrimSpace(raw), &a); err != nil {
		t.Fatalf("alert line %q: %v", raw, err)
	}
	if a.Event != alertFailed || a.Level != "ALERT" || !strings.Contains(a.Error, persist.EnvDatabaseURL) || a.ConfigHash == "" {
		t.Errorf("alert %+v", a)
	}
}

func TestDiscrepancyAlertCounts(t *testing.T) {
	r := Report{Findings: []Finding{{Category: CatNegative}, {Category: CatNegative}, {Category: CatNoPlace}}}
	var errb bytes.Buffer
	path := filepath.Join(t.TempDir(), "a.log")
	if err := emitAlert(&errb, path, discrepancyAlert(asOf, r, "r.md")); err != nil {
		t.Fatal(err)
	}
	if err := emitAlert(&errb, path, discrepancyAlert(asOf, r, "r.md")); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("alert log has %d lines, want 2 (appended)", len(lines))
	}
	var a Alert
	if err := json.Unmarshal([]byte(lines[0]), &a); err != nil {
		t.Fatal(err)
	}
	if a.Event != alertDiscrepancy || a.Total != 3 || a.Counts[string(CatNegative)] != 2 || a.Counts[string(CatNoPlace)] != 1 {
		t.Errorf("alert %+v", a)
	}
}

// ISS-396③: the expiry grace is its own key, RECONCILE-V1
// reconcile.expiry_grace_ms (placeholder 600000), not an asset_tx key.
func TestGraceFromItsOwnKey(t *testing.T) {
	snap, err := loadConfig("../../../data/config", "")
	if err != nil {
		t.Fatal(err)
	}
	g, err := graceFrom(snap)
	if err != nil {
		t.Fatal(err)
	}
	if g != 600000*time.Millisecond {
		t.Fatalf("grace %s, want 10m0s from reconcile.expiry_grace_ms", g)
	}
}
