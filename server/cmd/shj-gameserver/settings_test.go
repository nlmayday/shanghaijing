package main

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// dataDir is the repository data/ (config, schema, maps); it is in the
// test data stamp (tools/checks/data_stamp.sh).
var dataDir = filepath.Join("..", "..", "..", "data")

// devEnv is a complete development environment. The stores are never
// reached by these tests (settings and preparation do no IO besides files).
func devEnv(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"SHJ_ENV":                "dev",
		"SHJ_DATABASE_URL":       "postgres://shj@127.0.0.1:1/shj?sslmode=disable",
		"SHJ_REDIS_URL":          "redis://127.0.0.1:1/0",
		"SHJ_ALLOWED_ORIGINS":    "http://localhost:5173, http://127.0.0.1:18020",
		"SHJ_GM_KEY":             strings.Repeat("g", 24),
		"SHJ_TELEMETRY_ANON_KEY": strings.Repeat("a", 32),
		"SHJ_TELEMETRY_DIR":      t.TempDir(),
		"SHJ_GAME_ADDR":          "127.0.0.1:0",
		"SHJ_GM_ADDR":            "127.0.0.1:0",
		"SHJ_CONFIG_DIR":         filepath.Join(dataDir, "config"),
	}
}

func getenvOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

// Every required variable that is missing is named; the process does not
// start with a partial environment (P1-D11).
func TestP1D11MissingEnvironmentNamed(t *testing.T) {
	required := []string{"SHJ_ENV", "SHJ_DATABASE_URL", "SHJ_REDIS_URL", "SHJ_ALLOWED_ORIGINS", "SHJ_GM_KEY",
		"SHJ_TELEMETRY_ANON_KEY", "SHJ_GAME_ADDR", "SHJ_GM_ADDR", "SHJ_CONFIG_DIR"}
	for _, name := range required {
		env := devEnv(t)
		delete(env, name)
		_, err := loadSettings(getenvOf(env))
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: %v", name, err)
		}
	}
	_, err := loadSettings(getenvOf(map[string]string{}))
	for _, name := range required {
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("empty environment does not name %s: %v", name, err)
		}
	}
	if _, err := loadSettings(getenvOf(devEnv(t))); err != nil {
		t.Fatalf("complete development environment: %v", err)
	}
}

// Values that would weaken the deployment are refused before anything
// listens: a GM address that is not loopback or private (NFR-SEC-004), short
// keys, localhost origins in a formal environment, unknown environments.
func TestP1D11UnsafeSettingsRefused(t *testing.T) {
	cases := []struct {
		name, key, value string
		want             error
	}{
		{"gm every interface", "SHJ_GM_ADDR", "0.0.0.0:18040", gmapi.ErrPublicAddr},
		{"gm empty host", "SHJ_GM_ADDR", ":18040", gmapi.ErrPublicAddr},
		{"gm public", "SHJ_GM_ADDR", "8.8.8.8:18040", gmapi.ErrPublicAddr},
		{"gm short key", "SHJ_GM_KEY", "short", nil},
		{"short anon key", "SHJ_TELEMETRY_ANON_KEY", "abc", nil},
		{"unknown environment", "SHJ_ENV", "prod", nil},
		{"origin not a URL", "SHJ_ALLOWED_ORIGINS", "localhost:5173", nil},
		{"node id with colon", "SHJ_NODE_ID", "a:b", nil},
		{"bad proxy prefix", "SHJ_TRUSTED_PROXIES", "not-a-prefix/99", nil},
		{"bad hash concurrency", "SHJ_HASH_CONCURRENCY", "0", nil},
		// ISS-407④: Snowflake node 1023 is reserved for migrations.
		{"reserved id node", "SHJ_ID_NODE", "1023", id.ErrReservedNode},
	}
	for _, c := range cases {
		env := devEnv(t)
		env[c.key] = c.value
		_, err := loadSettings(getenvOf(env))
		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	env := devEnv(t)
	env["SHJ_ENV"] = "production"
	env["SHJ_ALLOWED_ORIGINS"] = "https://play.example.test,http://localhost:5173"
	if _, err := loadSettings(getenvOf(env)); err == nil || !strings.Contains(err.Error(), "localhost") {
		t.Errorf("production with a localhost origin: %v", err)
	}
}

// A formal environment refuses the development shortcuts: no full name word
// list (DEC-2026-113) and the real-name pass-through (DEC-2026-106⑤; the
// real checker arrives with P8, so a formal environment cannot start yet).
func TestP1D11FormalEnvironmentRefusesDevShortcuts(t *testing.T) {
	env := devEnv(t)
	env["SHJ_ENV"] = "production"
	env["SHJ_ALLOWED_ORIGINS"] = "https://play.example.test"
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prepare(context.Background(), s, discardLog()); !errors.Is(err, account.ErrWordlistRequired) {
		t.Errorf("production without a word list: %v", err)
	}
	words := filepath.Join(t.TempDir(), "words.txt")
	if err := os.WriteFile(words, []byte("# list\n坏词\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env["SHJ_NAME_WORDLIST_PATH"] = words
	if s, err = loadSettings(getenvOf(env)); err != nil {
		t.Fatal(err)
	}
	if _, err := prepare(context.Background(), s, discardLog()); !errors.Is(err, account.ErrPassthroughInFormalEnv) {
		t.Errorf("production with the real-name pass-through: %v", err)
	}
}

// The development configuration assembles: configuration loaded and bound,
// every map baked and loaded, the world runtime and the account rules wired.
func TestP1D11DevelopmentAssembles(t *testing.T) {
	s, err := loadSettings(getenvOf(devEnv(t)))
	if err != nil {
		t.Fatal(err)
	}
	p, err := prepare(context.Background(), s, discardLog())
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if p.configHash == "" || len(p.mapIDs) == 0 || p.runtime == nil {
		t.Fatalf("prepared %q maps %v runtime %v", p.configHash, p.mapIDs, p.runtime != nil)
	}
	for _, id := range p.mapIDs {
		if strings.HasPrefix(id, "test_") {
			t.Errorf("sample map %s is run", id)
		}
	}
	// P1-D15 follow-up: the test range field loads by its type, apart from
	// the run maps and the landing table.
	if f := p.rangeFields["test_range"]; f == nil || !f.IsTestRange() {
		t.Errorf("test range field not loaded: %v", p.rangeFields)
	}
	if _, ok := p.landings["test_range"]; ok {
		t.Error("test range field among the landings")
	}
	if !p.debugUnlock || p.gmDisabled {
		t.Errorf("development: debug unlock %v, GM disabled %v", p.debugUnlock, p.gmDisabled)
	}
	// P2-B04: the asset executor's two required settings come from
	// ASSET-TX-V1 (commit timeout 05_technology/01 §4.1; retention 7 days,
	// DEC-2026-168①).
	if c := p.assetTx.Config; c.CommitTimeout != 5*time.Second || c.ResultRetention != 7*24*time.Hour {
		t.Errorf("asset tx config %+v", c)
	}
}

// SHJ_TRUSTED_PROXIES=private trusts the private ranges (RFC 1918, IPv6
// unique-local) a Docker network uses, so compose need not spell subnets;
// public peers stay untrusted (P1-D12).
func TestP1D12TrustedProxiesPrivate(t *testing.T) {
	env := devEnv(t)
	env["SHJ_TRUSTED_PROXIES"] = "private"
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	trusted := func(a netip.Addr) bool {
		for _, p := range s.trustedProxies {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	for _, a := range []netip.Addr{netip.AddrFrom4([4]byte{10, 1, 2, 3}), netip.AddrFrom4([4]byte{172, 18, 0, 5}),
		netip.AddrFrom4([4]byte{192, 168, 9, 9}), netip.MustParseAddr("fd00::1")} {
		if !trusted(a) {
			t.Errorf("%s not trusted", a)
		}
	}
	for _, a := range []netip.Addr{netip.AddrFrom4([4]byte{8, 8, 8, 8}), netip.AddrFrom4([4]byte{172, 32, 0, 1})} {
		if trusted(a) {
			t.Errorf("%s trusted", a)
		}
	}
}

// A configuration that fails validation stops the process with the reason
// instead of starting in a degraded state.
func TestP1D11BrokenConfigurationRefusesStart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "config")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(dataDir, "config"))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "world", "zz_broken.yaml"), []byte("rows: [unclosed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := devEnv(t)
	env["SHJ_CONFIG_DIR"] = dir
	env["SHJ_SCHEMA_DIR"] = filepath.Join(dataDir, "schema")
	env["SHJ_MAPS_DIR"] = filepath.Join(dataDir, "maps")
	var out strings.Builder
	err := run(context.Background(), []string{"serve"}, getenvOf(env), &out)
	if err == nil || !strings.Contains(err.Error(), "zz_broken") {
		t.Fatalf("broken configuration: %v", err)
	}
}
