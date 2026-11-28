package gamedata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// P0-D06: Build keeps the snapshot even when files are invalid (shj-cfg check
// reports every problem against all 26 checks), rows know their file,
// release.yaml carries validation_id, and parameter references are resolved
// into the snapshot next to their strings (data/README.md §6 step 4).

func TestBuildReturnsSnapshotWithIssues(t *testing.T) {
	cfg, sch := fixture(t)
	p := filepath.Join(cfg, "fx", "beta", "part2.yaml")
	src, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(src), "range_m: 3", "range_m: 3.2", 1)), 0o644)
	snap, issues, err := loader(t, sch).Build(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if snap == nil || len(issues) == 0 {
		t.Fatalf("Build: snapshot %v, issues %v", snap, issues)
	}
	if len(snap.Rows("fx/beta")) != 2 {
		t.Fatal("rows of the invalid table missing from the built snapshot")
	}
}

func TestBuildUnreadableDir(t *testing.T) {
	_, sch := fixture(t)
	if _, _, err := loader(t, sch).Build(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing dir built")
	}
}

func TestTableRowsKnowTheirFile(t *testing.T) {
	cfg, sch := fixture(t)
	snap, err := loader(t, sch).Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rows := snap.TableRows("fx/beta")
	if len(rows) != 2 || rows[0].File != "fx/beta/part1.yaml" || rows[1].File != "fx/beta/part2.yaml" {
		t.Fatalf("TableRows: %+v", rows)
	}
	rows[0].Data["id"] = "tampered"
	if snap.TableRows("fx/beta")[0].Data["id"] != "b1" {
		t.Fatal("TableRows returned shared data")
	}
}

func TestReleaseValidationID(t *testing.T) {
	cfg, sch := fixture(t)
	os.WriteFile(filepath.Join(cfg, "release.yaml"), []byte(`config_version: CV-20261128-01
effective_at: "2026-11-28T00:00:00Z"
change_id: CHG-1
validation_id: VAL-abc
approval_ids: [APR-1, APR-2]
change_levels: [C1]
`), 0o644)
	snap, err := loader(t, sch).Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	id := snap.Identity()
	if id.ValidationID != "VAL-abc" || !id.Release || len(id.ApprovalIDs) != 2 {
		t.Fatalf("identity %+v", id)
	}
}

func TestWithIdentityCopies(t *testing.T) {
	cfg, sch := fixture(t)
	snap, err := loader(t, sch).Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	id := snap.Identity()
	id.ValidationID = "VAL-x"
	stamped := snap.WithIdentity(id)
	if stamped.Identity().ValidationID != "VAL-x" || snap.Identity().ValidationID != "" {
		t.Fatal("WithIdentity changed the original or did not stamp the copy")
	}
	if len(stamped.Rows("fx/alpha")) != 2 {
		t.Fatal("stamped copy lost its tables")
	}
}

func TestParamRefsResolved(t *testing.T) {
	cfg, sch := fixture(t)
	snap, err := loader(t, sch).Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p, err := snap.ResolveParam("param:FX-RATES-V1/base_rate")
	if err != nil || p.Type != "_bps" || p.Value != int64(250) {
		t.Fatalf("ResolveParam: %+v, %v", p, err)
	}
	for _, bad := range []string{"param:FX-RATES-V9/base_rate", "param:FX-RATES-V1/nope", "FX-RATES-V1/base_rate"} {
		if _, err := snap.ResolveParam(bad); err == nil {
			t.Errorf("ResolveParam(%q) resolved", bad)
		}
	}
	uses := snap.ParamUses()
	if len(uses) != 1 {
		t.Fatalf("ParamUses: %+v", uses)
	}
	u := uses[0]
	if u.Table != "fx/alpha" || u.Row != "a1" || u.Path != "/rate_ref" || u.Ref != "param:FX-RATES-V1/base_rate" || !u.Resolved || u.Value != int64(250) {
		t.Fatalf("ParamUse %+v", u)
	}
}
