package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// P2-B17: player registration refuses bot_ names, so run no longer has a
// registration path: -register is refused with a pointer to provision.
func TestRunRegisterFlagRefused(t *testing.T) {
	var errOut bytes.Buffer
	_, err := parseRun([]string{"-base", "http://127.0.0.1:1", "-register"}, &errOut, func(string) string { return "" })
	if err == nil {
		t.Fatal("run -register accepted")
	}
	if !strings.Contains(err.Error(), "provision") {
		t.Errorf("error does not point to provision: %v", err)
	}
	if _, err := parseRun([]string{"-base", "http://127.0.0.1:1"}, &errOut, func(string) string { return "" }); err != nil {
		t.Errorf("plain run refused: %v", err)
	}
}

// A short pool is an error that names provision; nothing new is added to
// the pool file.
func TestPlanShortPoolPointsToProvision(t *testing.T) {
	file := filepath.Join(t.TempDir(), "accounts.json")
	p, err := loadPool(file)
	if err != nil {
		t.Fatal(err)
	}
	_, err = plan(p, 2, "hunt", false)
	if !errors.Is(err, errNoAccounts) {
		t.Fatalf("err = %v, want errNoAccounts", err)
	}
	if !strings.Contains(err.Error(), "provision") || strings.Contains(err.Error(), "-register") {
		t.Errorf("message: %v", err)
	}
	if len(p.Accounts) != 0 {
		t.Errorf("pool grew to %d accounts", len(p.Accounts))
	}
}
