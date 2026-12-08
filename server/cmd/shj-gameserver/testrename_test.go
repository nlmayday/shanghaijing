package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
)

// RenameTestCharacters is assembled in dev and test only, and only on the
// operations listener: the player listener answers 404 (总指挥 2026-12-08).
func TestRenameTestCharactersOnlyOnOpsPort(t *testing.T) {
	_, a, env, stop := startSmoke(t)
	defer func() { _ = stop() }()
	post := func(base string) (int, string) {
		t.Helper()
		r, _ := http.NewRequest(http.MethodPost, base+gmapi.DebugRoutePrefix+gmapi.TestRenameMethod, strings.NewReader(`{}`))
		r.Header.Set(gmapi.HeaderGMKey, env["SHJ_GM_KEY"])
		r.Header.Set(gmapi.HeaderSession, "rename-sess")
		r.Header.Set(gmapi.HeaderOperator, "rename-op")
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if code, body := post("http://" + a.game.String()); code != http.StatusNotFound {
		t.Errorf("player listener: %d %s", code, body)
	}
	code, body := post("http://" + a.gm.String())
	var resp struct {
		Mode     string `json:"mode"`
		PlanHash string `json:"plan_hash"`
	}
	if code != http.StatusOK || json.Unmarshal([]byte(body), &resp) != nil || resp.Mode != "DRY_RUN" || len(resp.PlanHash) != 64 {
		t.Errorf("operations listener: %d %s", code, body)
	}
}

// Formal environments get no rename hook, like bot provisioning.
func TestTestRenameOnlyInDevAndTest(t *testing.T) {
	rules := gmapi.TestRenameRules{ReadablePrefixes: []string{"测试"}, NamePrefix: "测试", SuffixChars: 4, Pool: []rune("甲乙"), MaxAttempts: 4}
	for env, want := range map[account.Environment]bool{account.EnvDev: true, account.EnvTest: true,
		account.EnvStaging: false, account.EnvProduction: false} {
		if got := testRenameFor(env, rules, nil, nil, account.NameRules{}) != nil; got != want {
			t.Errorf("%s: hook %v, want %v", env, got, want)
		}
	}
}
