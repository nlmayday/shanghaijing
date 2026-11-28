package calc

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

var repoSchemaCommon = filepath.Join("..", "..", "..", "..", "data", "schema", "_common")

// overlayTree copies the overlay fixture and the real schema/_common into a
// temp tree and returns the config and schema dirs.
func overlayTree(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	copyDir(t, filepath.Join("testdata", "overlay"), root)
	copyDir(t, repoSchemaCommon, filepath.Join(root, "schema", "_common"))
	return filepath.Join(root, "config"), filepath.Join(root, "schema")
}

func copyDir(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// fileHashes hashes every file under dir (the data/config 文件哈希).
func fileHashes(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		out[p] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// fixtureBinder binds combat from testdata, with the crit cap taken from
// FX-RATES-V1/base_rate and the PVE damage coefficient from fx/rates r1, so
// both override forms change a visible number.
func fixtureBinder(t testing.TB) Binder {
	return func(src bind.Source) bind.Bundle {
		b := fixtureBundle(t)
		b.ConfigHash = src.Hash()
		p := combatFixture(t)
		capBPS, err := (bind.Resolver{Src: src}).Int("param:FX-RATES-V1/base_rate")
		if err != nil {
			b.Combat.Err = err
			return b
		}
		p.CritCap = num.BPS(capBPS)
		for _, r := range src.ActiveRows("fx/rates") {
			if r["id"] == "r1" {
				for i := range p.Scenes {
					if p.Scenes[i].Scene == "PVE" {
						p.Scenes[i].Damage = num.RatioFP(r["damage_fp"].(int64))
					}
				}
			}
		}
		p.ConfigHash = src.Hash()
		b.Combat.Params = p
		return b
	}
}

func overlayServer(t *testing.T) (*Server, string) {
	t.Helper()
	cfg, sch := overlayTree(t)
	reg, err := schema.Load(sch)
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC))
	envs := LoadSnapshotEnvs(&gamedata.Loader{Schemas: reg, Clock: clk}, cfg, fixtureBinder(t), clk)
	if _, err := envs.Base(); err != nil {
		t.Fatalf("fixture config did not load: %v", err)
	}
	return New(Config{Envs: envs, Clock: clk}), cfg
}

func critRequest(ovs ...*pb.ParamOverride) *pb.CalcDamageRequest {
	r := standardDamage("PVE")
	r.Attacker.CritChanceBps = 9000
	r.Ctx.Overrides = ovs
	return r
}

// 参数覆盖只在本次请求生效 (P0-D15 测试先行第 3 条; data/README.md §6).
func TestOverridesApplyToOneRequestOnly(t *testing.T) {
	s, cfg := overlayServer(t)
	before := fileHashes(t, cfg)

	var base pb.CalcDamageResponse
	mustOK(t)(doCall(t, s, "CalcDamage", critRequest(), &base))
	if base.GetCrit().GetSceneCapBps() != 7500 || len(base.GetMeta().GetOverridesApplied()) != 0 {
		t.Fatalf("base: %+v", base.GetCrit())
	}

	ov := &pb.ParamOverride{Key: "param:FX-RATES-V1/base_rate", Value: "6000"}
	var over pb.CalcDamageResponse
	mustOK(t)(doCall(t, s, "CalcDamage", critRequest(ov), &over))
	if over.GetCrit().GetSceneCapBps() != 6000 {
		t.Fatalf("param override not applied: %+v", over.GetCrit())
	}
	if got := over.GetMeta().GetOverridesApplied(); len(got) != 1 || got[0].GetKey() != ov.Key || got[0].GetValue() != "6000" {
		t.Fatalf("overrides_applied %v", got)
	}
	if over.GetMeta().GetConfigHash() != base.GetMeta().GetConfigHash() {
		t.Fatal("override changed the reported config hash")
	}

	var again pb.CalcDamageResponse
	mustOK(t)(doCall(t, s, "CalcDamage", critRequest(), &again))
	if again.GetCrit().GetSceneCapBps() != 7500 || again.GetNormalDamage() != base.GetNormalDamage() {
		t.Fatalf("result did not return to base: %+v", again.GetCrit())
	}

	row := &pb.ParamOverride{Key: "row:fx/rates/r1/damage_fp", Value: "5000"}
	var rowResp pb.CalcDamageResponse
	mustOK(t)(doCall(t, s, "CalcDamage", critRequest(row), &rowResp))
	if rowResp.GetNormalDamage() != 53 { // floor(106.25 × 0.5)
		t.Fatalf("row override: normal %d, want 53", rowResp.GetNormalDamage())
	}

	after := fileHashes(t, cfg)
	if len(before) != len(after) {
		t.Fatalf("files added or removed under data/config: %d → %d", len(before), len(after))
	}
	for p, h := range before {
		if after[p] != h {
			t.Fatalf("%s changed", p)
		}
	}
}

// Overrides that do not resolve, have the wrong shape, or make the snapshot
// fail validation are rejected with INVALID_ARGUMENT.
func TestBadOverridesRejected(t *testing.T) {
	s, _ := overlayServer(t)
	for _, ov := range []*pb.ParamOverride{
		{Key: "param:FX-RATES-V1/nope", Value: "1"},
		{Key: "param:NOPE-V1/base_rate", Value: "1"},
		{Key: "param:FX-RATES-V1/base_rate", Value: "[1]"},
		{Key: "param:FX-RATES-V1/base_rate", Value: `"x"`},
		{Key: "param:FX-RATES-V1/base_rate", Value: "{bad"},
		{Key: "param:FX-RATES-V1/windows", Value: "1"},
		{Key: "row:fx/rates/r9/damage_fp", Value: "1"},
		{Key: "row:fx/rates/r1/no_such_field", Value: "1"},
		{Key: "row:fx/nope/r1/damage_fp", Value: "1"},
		{Key: "row:fx/rates/r1/damage_fp", Value: "30000"}, // schema maximum 20000
		{Key: "col:realm/realm_nodes/K", Value: "1"},
		{Key: "", Value: "1"},
	} {
		code, er := doCall(t, s, "CalcDamage", critRequest(ov), &pb.CalcDamageResponse{})
		if code != http.StatusBadRequest || er.GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Errorf("%s=%s: status %d %v", ov.Key, ov.Value, code, er)
		}
	}
	dup := []*pb.ParamOverride{{Key: "param:FX-RATES-V1/base_rate", Value: "1"}, {Key: "param:FX-RATES-V1/base_rate", Value: "2"}}
	if code, _ := doCall(t, s, "CalcDamage", critRequest(dup...), &pb.CalcDamageResponse{}); code != http.StatusBadRequest {
		t.Errorf("duplicate key: status %d", code)
	}
}

func TestConfigStatusAndCatalogFromSnapshot(t *testing.T) {
	s, _ := overlayServer(t)
	var st pb.GetConfigStatusResponse
	mustOK(t)(doCall(t, s, "GetConfigStatus", &pb.GetConfigStatusRequest{}, &st))
	if len(st.GetChecks()) < 26 || st.GetChecks()[0].GetCheckId() != "CFG-CHK-001" || st.GetChecks()[25].GetCheckId() != "CFG-CHK-026" {
		t.Fatalf("checks %v", st.GetChecks())
	}
	var fx *pb.ConfigDomain
	for _, d := range st.GetDomains() {
		if d.GetDomainId() == "fx" {
			fx = d
		}
	}
	if fx == nil || !fx.GetHasData() || fx.GetTableCount() != 1 {
		t.Fatalf("domains %v", st.GetDomains())
	}
	if st.GetLoadedAtUnixMs() == 0 {
		t.Fatal("loaded_at missing")
	}
	var cat pb.GetCatalogResponse
	mustOK(t)(doCall(t, s, "GetCatalog", &pb.GetCatalogRequest{}, &cat))
	var params, scenes, stats []string
	for _, e := range cat.GetEntries() {
		switch e.GetKind() {
		case "param":
			params = append(params, e.GetId())
		case "scene_type":
			scenes = append(scenes, e.GetId())
		case "stat":
			stats = append(stats, e.GetId())
		}
	}
	sort.Strings(params)
	if len(params) != 2 || params[0] != "param:FX-RATES-V1/base_rate" {
		t.Fatalf("param entries %v", params)
	}
	if len(scenes) != 5 || len(stats) == 0 {
		t.Fatalf("scene %v stat %v", scenes, stats)
	}
}

// A configuration that fails to load still serves the status page: every
// issue is listed and calculations answer INTERNAL with the reason.
func TestFailedLoadReportsIssues(t *testing.T) {
	cfg, sch := overlayTree(t)
	if err := os.WriteFile(filepath.Join(cfg, "fx", "rates.yaml"), []byte("table: rates\nrows:\n  - id: r1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := schema.Load(sch)
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC))
	s := New(Config{Envs: LoadSnapshotEnvs(&gamedata.Loader{Schemas: reg, Clock: clk}, cfg, fixtureBinder(t), clk), Clock: clk})
	var st pb.GetConfigStatusResponse
	mustOK(t)(doCall(t, s, "GetConfigStatus", &pb.GetConfigStatusRequest{}, &st))
	failed := 0
	for _, c := range st.GetChecks() {
		if c.GetState() == pb.CheckState_CHECK_STATE_FAIL {
			failed++
		}
	}
	if failed == 0 {
		t.Fatalf("no failed check: %v", st.GetChecks())
	}
	code, er := doCall(t, s, "CalcDamage", standardDamage("PVE"), &pb.CalcDamageResponse{})
	if code != http.StatusInternalServerError || er.GetCode() != pb.ErrorCode_ERROR_CODE_INTERNAL {
		t.Fatalf("calc on failed config: %d %v", code, er)
	}
}
