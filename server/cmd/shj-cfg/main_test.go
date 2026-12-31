package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

var repoSchema = filepath.Join("..", "..", "..", "data", "schema")

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// workspace is a root with config/ holding two examples whose references
// resolve (eco/currencies, pk/bounty_rules) and an empty document tree.
func workspace(t *testing.T) (root, cfg string) {
	t.Helper()
	root = t.TempDir()
	cfg = filepath.Join(root, "config")
	for _, n := range []string{"eco/currencies", "pk/bounty_rules"} {
		dom, table := filepath.Split(n)
		copyFile(t, filepath.Join(repoSchema, dom, "examples", table+".yaml"), filepath.Join(cfg, n+".yaml"))
	}
	params := filepath.Join(cfg, "eco", "params", "ECO-TAX-RULES-V1.yaml")
	os.MkdirAll(filepath.Dir(params), 0o755)
	if err := os.WriteFile(params, []byte(taxParams), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, cfg
}

const taxParams = `param_set: ECO-TAX-RULES-V1
sources: [02_requirements/11§7.4]
meta: {id: eco-tax-rules-v1, schema_version: 1, content_version: 1, status: draft, display_name_key: loc.eco.tax.name,
  owner_role: system_design, effective_at: "2026-11-27T00:00:00Z", expires_at: null, environment_scope: [test],
  server_scope: [all], tags: [], change_id: CHG-EXAMPLE-1}
params:
  transfer_tax_rate_bps: {type: _bps, value: 500}
  transfer_min_tax: {type: _amount, value: 1}
`

func run(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	app := app{clock: clock.NewFake(time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC)), out: &out}
	if len(args) > 0 && args[0] == "check" {
		args = append(args[:len(args):len(args)], "-scope", "none") // the workspace holds none of the stage's objects
	}
	code := app.run(args)
	return code, out.String()
}

func numberedLines(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "CFG-CHK-") {
			lines = append(lines, l)
		}
	}
	return lines
}

func TestCheckPrints26Lines(t *testing.T) {
	root, cfg := workspace(t)
	code, out := run(t, "check", "-config", cfg, "-schema", repoSchema, "-root", root)
	if code != exitOK {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	lines := numberedLines(out)
	if len(lines) != 26 {
		t.Fatalf("%d numbered lines:\n%s", len(lines), out)
	}
	status := regexp.MustCompile(`^CFG-CHK-0\d\d\s+(生效|该域尚无数据|未启用|未登记)\s+\S+\s+\S`)
	for _, l := range lines {
		if !status.MatchString(l) {
			t.Errorf("line without id, status and description: %q", l)
		}
	}
	if !strings.Contains(out, "validation_id: VAL-") {
		t.Errorf("passing check issued no validation_id:\n%s", out)
	}
}

func TestCheckBlockingExitsNonZero(t *testing.T) {
	root, cfg := workspace(t)
	p := filepath.Join(cfg, "eco", "currencies.yaml")
	src, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(src), "currency_id: SPIRIT_STONE", "currency_id: XUAN_JADE", 1)), 0o644)
	code, out := run(t, "check", "-config", cfg, "-schema", repoSchema, "-root", root)
	if code != exitFail || !strings.Contains(out, "escrow_currency") || strings.Contains(out, "validation_id: VAL-") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

func TestCheckJSON(t *testing.T) {
	root, cfg := workspace(t)
	jsonPath := filepath.Join(root, "report.json")
	if code, out := run(t, "check", "-config", cfg, "-schema", repoSchema, "-root", root, "-json", jsonPath); code != exitOK {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	b, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Identity struct {
			ConfigHash string `json:"config_hash"`
		} `json:"identity"`
		Blocking     bool   `json:"blocking"`
		ValidationID string `json:"validation_id"`
		Results      []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"results"`
		Documents []struct {
			File string `json:"file"`
		} `json:"documents"`
	}
	if err := json.Unmarshal(b, &rep); err != nil {
		t.Fatal(err)
	}
	// 26 numbered checks + 29 extras (CFG-X-NPC-ASSET for the NPC sprite ID; CFG-X-BASIC-TIMING since P1-S07; six more in P2-S02; CFG-X-ASSET-TX in P2-B04;
	// CFG-X-POTION-EFFECT for ISS-263④; CFG-X-TEST-RENAME for the GM test rename; CFG-X-LOOT-OWNERSHIP in P2-A12a;
	// CFG-X-QUEST-NPC-SERVICE 2026-12-26; CFG-X-INTERACT-GROUP in P2-A19; CFG-X-ESCORT in P2-A18; CFG-X-OBJ-PREREQ in P2-B21; CFG-X-HP-REGEN-REALM for ISS-360; CFG-X-QUEST-TRIGGER in P2-B20; CFG-X-QUEST-AGGRO and CFG-X-SPAWN-BAND for ISS-371; CFG-X-RECONCILE for ISS-396; CFG-X-EVENT-SOURCE in P2-D13; CFG-X-CODE-REUSE for ISS-401; CFG-X-SKILL-ANIM 2026-12-31).
	if len(rep.Results) != 69 || rep.Blocking || len(rep.Identity.ConfigHash) != 64 || !strings.HasPrefix(rep.ValidationID, "VAL-"+rep.Identity.ConfigHash[:12]) {
		t.Fatalf("report %+v", rep)
	}
	if len(rep.Documents) < 2 {
		t.Fatalf("testcase examples not checked: %+v", rep.Documents)
	}
}

func TestCheckReleaseModeNeedsIdentity(t *testing.T) {
	root, cfg := workspace(t)
	code, out := run(t, "check", "-config", cfg, "-schema", repoSchema, "-root", root, "-release")
	if code != exitFail || !strings.Contains(out, "CFG-CHK-013") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

func TestCheckValidatesTestcaseDocuments(t *testing.T) {
	root, cfg := workspace(t)
	copyFile(t, filepath.Join(repoSchema, "testcase", "examples", "testcase.example.yaml"), filepath.Join(root, "content", "x", "good.testcase.yaml"))
	copyFile(t, filepath.Join(repoSchema, "testcase", "examples", "loadout.example.yaml"), filepath.Join(root, "data", "loadouts", "good.loadout.yaml"))
	if code, out := run(t, "check", "-config", cfg, "-schema", repoSchema, "-root", root); code != exitOK {
		t.Fatalf("valid documents rejected, exit %d:\n%s", code, out)
	}
	os.WriteFile(filepath.Join(root, "content", "x", "bad.testcase.yaml"), []byte("kind: testcase\n"), 0o644)
	code, out := run(t, "check", "-config", cfg, "-schema", repoSchema, "-root", root)
	if code != exitFail || !strings.Contains(out, "bad.testcase.yaml") {
		t.Fatalf("invalid testcase accepted, exit %d:\n%s", code, out)
	}
}

func TestHash(t *testing.T) {
	_, cfg := workspace(t)
	code, out := run(t, "hash", "-config", cfg, "-schema", repoSchema)
	if code != exitOK || !regexp.MustCompile(`(?m)^config_hash [0-9a-f]{64}$`).MatchString(out) || !strings.Contains(out, "eco/currencies") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	_, again := run(t, "hash", "-config", cfg, "-schema", repoSchema)
	if again != out {
		t.Fatal("hash not stable")
	}
}

func TestDoc(t *testing.T) {
	root, cfg := workspace(t)
	outFile := filepath.Join(root, "doc.md")
	code, out := run(t, "doc", "-config", cfg, "-schema", repoSchema, "-out", outFile)
	if code != exitOK {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	b, _ := os.ReadFile(outFile)
	doc := string(b)
	for _, want := range []string{"eco/currencies", "pk/bounty_rules", "spirit_stone", "SPIRIT_STONE", "config_hash"} {
		if !strings.Contains(doc, want) {
			t.Errorf("doc lacks %q", want)
		}
	}
}

func TestUsage(t *testing.T) {
	if code, _ := run(t); code != exitUsage {
		t.Fatalf("no args: exit %d", code)
	}
	if code, _ := run(t, "nope"); code != exitUsage {
		t.Fatalf("unknown: exit %d", code)
	}
}

func TestCheckTextCatalog(t *testing.T) {
	root, cfg := workspace(t)
	_, out := run(t, "check", "-config", cfg, "-schema", repoSchema, "-root", root)
	if !regexp.MustCompile(`(?m)^CFG-CHK-011\s+未启用`).MatchString(out) {
		t.Fatalf("CFG-CHK-011 without a catalog:\n%s", out)
	}
	catalog := filepath.Join(root, "text.yaml")
	os.WriteFile(catalog, []byte("keys: []\nresources: []\n"), 0o644)
	code, out := run(t, "check", "-config", cfg, "-schema", repoSchema, "-root", root, "-text", catalog)
	if code != exitOK || !regexp.MustCompile(`(?m)^CFG-CHK-011\s+生效\s+告警`).MatchString(out) {
		t.Fatalf("CFG-CHK-011 with an empty catalog, exit %d:\n%s", code, out)
	}
}

func TestCheckHasNoUnregisteredLine(t *testing.T) {
	root, cfg := workspace(t)
	_, out := run(t, "check", "-config", cfg, "-schema", repoSchema, "-root", root)
	if regexp.MustCompile(`(?m)^\s*CFG-\S+\s+未登记`).MatchString(out) {
		t.Fatalf("unregistered line:\n%s", out)
	}
}

// P1-S05: check reads the map sources under <root>/data/maps.
func TestCheckValidatesMapSources(t *testing.T) {
	root, cfg := workspace(t)
	sample := filepath.Join("..", "..", "..", "data", "maps", "test_s05_square", "map.yaml")
	dst := filepath.Join(root, "data", "maps", "test_s05_square", "map.yaml")
	copyFile(t, sample, dst)
	if code, out := run(t, "check", "-config", cfg, "-schema", repoSchema, "-root", root); code != exitOK || !strings.Contains(out, "CFG-X-MAP-SOURCE 生效") {
		t.Fatalf("sample map rejected or not checked, exit %d:\n%s", code, out)
	}
	b, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, bytes.Replace(b, []byte("id: pool_a"), []byte("id: blk_wall"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := run(t, "check", "-config", cfg, "-schema", repoSchema, "-root", root)
	if code != exitFail || !strings.Contains(out, "blk_wall") {
		t.Fatalf("duplicate map object ID accepted, exit %d:\n%s", code, out)
	}
}
