package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"
)

// Alert events (NFR-OBS-002, NFR-OBS-003: asset reconciliation is
// monitored, asset duplication alerts).
const (
	alertDiscrepancy = "asset.reconcile.discrepancy"
	alertFailed      = "asset.reconcile.failed"
)

// Alert is one line of the alert log: JSON, one object per line.
type Alert struct {
	Time       string         `json:"time"`
	Level      string         `json:"level"`
	Event      string         `json:"event"`
	Total      int            `json:"total,omitempty"`
	Counts     map[string]int `json:"counts,omitempty"`
	Report     string         `json:"report,omitempty"`
	Commit     string         `json:"commit"`
	ConfigHash string         `json:"config_hash"`
	Error      string         `json:"error,omitempty"`
}

func newAlert(now time.Time, event string, h Header, report string) Alert {
	return Alert{Time: now.UTC().Format(time.RFC3339), Level: "ALERT", Event: event, Report: report,
		Commit: h.Build.Commit, ConfigHash: h.ConfigHash}
}

func discrepancyAlert(now time.Time, r Report, report string) Alert {
	a := newAlert(now, alertDiscrepancy, r.Header, report)
	a.Total = len(r.Findings)
	a.Counts = map[string]int{}
	for c, n := range r.Counts() {
		a.Counts[string(c)] = n
	}
	return a
}

// emitAlert writes the alert to stderr and, when path is set, appends it
// to the alert log.
func emitAlert(stderr io.Writer, path string, a Alert) error {
	line, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("reconcile: alert: %w", err)
	}
	line = append(line, '\n')
	if _, err := stderr.Write(line); err != nil {
		return fmt.Errorf("reconcile: alert to stderr: %w", err)
	}
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("reconcile: alert log: %w", err)
	}
	if _, err := f.Write(line); err != nil {
		_ = f.Close()
		return fmt.Errorf("reconcile: alert log: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("reconcile: alert log: %w", err)
	}
	return nil
}
