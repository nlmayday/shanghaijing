package bind

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline/timelinetest"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// formalTimeline binds the timeline kit from the formal configuration.
func formalTimeline(t *testing.T) (TimelineKit, []string) {
	t.Helper()
	snap := formalSnapshot(t)
	kit, gaps, err := Timeline(snap, Bind(snap))
	if err != nil {
		t.Fatalf("timeline: %v", err)
	}
	return kit, gaps
}

// The kernel parameters, the eight standard bars (23 §5,
// build_recommendation) and the basic attack intervals (class/classes) bind
// from the formal configuration; timeline.Params validates.
func TestTimelineBindsFromFormalConfig(t *testing.T) {
	kit, gaps := formalTimeline(t)
	p := kit.Params
	if err := p.Validate(); err != nil {
		t.Fatalf("timeline params: %v", err)
	}
	if p.Step != 50 || p.Metrics.Window != 60000 || p.Metrics.BurstWindow != 3000 || p.Metrics.RecoveryWindow != 5000 {
		t.Errorf("step %d metrics %+v", p.Step, p.Metrics)
	}
	if len(kit.Manuals) != 8 || len(kit.Realms) != 5 {
		t.Fatalf("manuals %d realms %v", len(kit.Manuals), kit.Realms)
	}
	sha := kit.Manuals["qmj_sha"]
	if sha.Class != "qmj" || sha.Role != "DPS" || sha.Basic.SkillID != "qmj_a0" || sha.Basic.Cooldown != 800 || sha.Basic.Route != skill.RouteBasic {
		t.Errorf("杀伐 %+v basic %+v", sha, sha.Basic)
	}
	var bar []build.SkillID
	for _, c := range sha.Bar {
		bar = append(bar, c.SkillID)
	}
	if !slices.Equal(bar, []build.SkillID{"qmj_a1", "qmj_a2", "qmj_s1"}) {
		t.Errorf("杀伐 bar %v", bar)
	}
	if kit.Manuals["zyw_jin"].Basic.Cooldown != 900 || kit.Manuals["zyw_jin"].Role != "TANK" || kit.Manuals["wly_feng"].Role != "CONTROL" {
		t.Errorf("金刚 basic %+v, 御风 role %s", kit.Manuals["zyw_jin"].Basic, kit.Manuals["wly_feng"].Role)
	}
	if len(gaps) == 0 {
		t.Error("effects the kernel cannot express are not reported")
	}
}

// Timeline contracts: field damage folds its ticks into the commit (腐灵毒雾
// 4 × 40% = 160%), repeated strikes multiply (万灵同契 3 × 65%), self shields
// and heals come from the skill's SHIELD and HEAL effects, and control
// effects become control status IDs (镇岳击 daze 0.6 s).
func TestTimelineContractsFromEffects(t *testing.T) {
	kit, _ := formalTimeline(t)
	get := func(m build.ManualID, id build.SkillID) skill.Contract {
		c, ok := kit.Manuals[m].Skills[id]
		if !ok {
			t.Fatalf("%s: no skill %s", m, id)
		}
		return c
	}
	if c := get("bcd_du", "bcd_a1"); c.Coefficient != 16000 {
		t.Errorf("腐灵毒雾 coefficient %d", c.Coefficient)
	}
	if c := get("wly_qi", "wly_q2"); c.Coefficient != 19500 {
		t.Errorf("万灵同契 coefficient %d", c.Coefficient)
	}
	if c := get("qmj_sha", "qmj_a2"); c.SelfShield != 1200 || c.Duration != 3000 {
		t.Errorf("御剑突进 shield %d for %d ms", c.SelfShield, c.Duration)
	}
	if c := get("zyw_jin", "zyw_a1"); !slices.Equal(c.ApplyEffectIDs, []string{"daze"}) || c.Duration != 600 {
		t.Errorf("镇岳击 controls %v for %d ms", c.ApplyEffectIDs, c.Duration)
	}
	if c := get("qmj_sha", "qmj_s1"); len(c.ApplyEffectIDs) != 0 {
		t.Errorf("断岳 carries non-control effects %v", c.ApplyEffectIDs)
	}
	hui := kit.Manuals["bcd_hui"].Mechanics[len(kit.Realms)-1]
	found := false
	for _, s := range hui.Skills {
		found = found || (s.Skill == "bcd_a2" && s.HealCoefficient == 12000 && s.HealMaxHP == 500)
	}
	if !found {
		t.Errorf("回春术 heal mod missing: %+v", hui.Skills)
	}
}

// skills.movement_rule and displacement_m bind into the contract (P1-A21
// request, P1-D18): DASH and DASH_TO_TARGET are the kernel's displacements;
// a rule the kernel has no displacement for (RETURN_POINT) stays empty.
func TestContractMovementBinds(t *testing.T) {
	kit, _ := formalTimeline(t)
	cases := []struct {
		m        build.ManualID
		id       build.SkillID
		movement string
		disp     int64
	}{
		{"qmj_sha", "qmj_a2", skill.MovementDash, 6000},      // 御剑突进 6 m
		{"qmj_sha", "qmj_s2", skill.MovementDashToTarget, 0}, // displacement_m null
		{"zyw_jin", "zyw_a3", skill.MovementDash, 4000},      // 破阵冲 4 m
		{"wly_feng", "wly_a3", skill.MovementDash, 4500},     // 御风步 4.5 m
		{"wly_feng", "wly_f2", "", 0},                        // RETURN_POINT: not a kernel displacement
		{"qmj_sha", "qmj_a1", "", 0},                         // no movement
	}
	for _, c := range cases {
		k, ok := kit.Manuals[c.m].Skills[c.id]
		if !ok {
			t.Errorf("%s: no skill %s", c.m, c.id)
			continue
		}
		if k.Movement != c.movement || int64(k.Displacement) != c.disp {
			t.Errorf("%s movement %q displacement %d, want %q %d", c.id, k.Movement, k.Displacement, c.movement, c.disp)
		}
	}
}

// skills.lifesteal_authorized binds into the contract (ISS-272③): only a
// row that sets it true is authorised; a missing column is false.
func TestContractLifestealAuthorizedBinds(t *testing.T) {
	for _, c := range []struct {
		row  map[string]any
		want bool
	}{
		{map[string]any{"id": "s1", "lifesteal_authorized": true}, true},
		{map[string]any{"id": "s2", "lifesteal_authorized": false}, false},
		{map[string]any{"id": "s3"}, false},
	} {
		k, err := contractOf(c.row, nil)
		if err != nil {
			t.Fatal(err)
		}
		if k.LifestealAuthorized != c.want {
			t.Errorf("%v: authorised %v, want %v", c.row, k.LifestealAuthorized, c.want)
		}
	}
}

// update rewrites the generated timeline testdata (go test -run
// TestFormalManualsGolden -update).
var update = flag.Bool("update", false, "rewrite the generated formal_manuals.json")

// formalManualsFile renders the eight manuals as the formal configuration
// binds them at 金丹 (04 §9.1 口径: nodes through 金丹), with their 04 §9.1
// static coefficients and the formal status dictionary.
func formalManualsFile(t *testing.T) []byte {
	t.Helper()
	snap := formalSnapshot(t)
	kit, _, err := Timeline(snap, Bind(snap))
	if err != nil {
		t.Fatal(err)
	}
	ruler, err := MatrixRuler(snap)
	if err != nil {
		t.Fatal(err)
	}
	jindan := slices.Index(kit.Realms, "jindan")
	if jindan < 0 {
		t.Fatal("no jindan realm")
	}
	f := timelinetest.FormalFile{
		Note: "Generated from data/config by gamedata/bind (TestFormalManualsGolden -update); do not edit. " +
			"Manuals at realm jindan (02_requirements/04 §9.1 口径), static = COMBAT-MATRIX-V1 rotation.static.",
		Realm: kit.Realms[jindan], Statuses: kit.Params.Combat.Control.Statuses}
	ids := make([]string, 0, len(kit.Manuals))
	for id := range kit.Manuals {
		ids = append(ids, string(id))
	}
	sort.Strings(ids)
	for _, id := range ids {
		mk := kit.Manuals[build.ManualID(id)]
		static, ok := ruler.Rotation.Static[mk.Manual]
		if !ok {
			t.Fatalf("no rotation.static for %s", mk.Manual)
		}
		f.Manuals = append(f.Manuals, timelinetest.FormalManual{Manual: mk.Manual, Class: mk.Class, Static: static, Basic: mk.Basic,
			Bar: mk.Bar, Mechanics: mk.Mechanics[jindan], AssumeTarget: mk.AssumeTarget})
	}
	b, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

// The timeline tests (P0-A13–A16) read the manuals from the generated
// rules/combat/timeline/testdata/formal_manuals.json because rules may not
// import gamedata; the file must equal the formal binding, so the tests
// always run the formal configuration's mechanics (G05 alignment: no
// hand-written manual copy).
func TestFormalManualsGolden(t *testing.T) {
	got := formalManualsFile(t)
	path := filepath.Join("..", "..", "rules", "combat", "timeline", "testdata", timelinetest.FormalFileName)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s differs from the formal binding; regenerate: go test ./internal/gamedata/bind -run TestFormalManualsGolden -update", path)
	}
}
