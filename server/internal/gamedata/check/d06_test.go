package check

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
)

// P1-D06: every new check has a deliberately wrong sample the loader rejects
// naming the table, the object ID and the reason; count-type checks run on
// the stage scope list and report what lies outside as "尚无数据".

// ---- skill telegraph against hit geometry (DEC-2026-114) ----

func telegraphFixture(t *testing.T, shape string, radius, length, width, angle any, asset any) *fixture {
	f := newFixture(t).use("skill/skills")
	r := f.row("skill/skills", 0)
	r["shape"], r["radius"], r["length"], r["width"], r["angle"] = shape, radius, length, width, angle
	r["telegraph_asset"] = asset
	return f
}

func TestSkillTelegraphMatchesGeometry(t *testing.T) {
	m := func(v float64) any { return v }
	for name, f := range map[string]*fixture{
		"circle": telegraphFixture(t, "CIRCLE", m(2.5), nil, nil, nil, "fx_telegraph_circle"),
		"sector": telegraphFixture(t, "SECTOR", m(6), nil, nil, int64(90), "fx_telegraph_sector"),
		// The line warning draws the protocol's rectangle (ShapeKind RECT,
		// rules/combat ShapeRect); LINE is no hit shape (P2-D04).
		"line": telegraphFixture(t, "RECT", nil, m(8), m(2), nil, "fx_telegraph_line"),
		// ISS-160: a single-target warning is the marker ring under the target,
		// drawn at a fixed client radius, so it needs no radius field.
		"single marker ring": telegraphFixture(t, "SINGLE", nil, nil, nil, nil, "fx_telegraph_circle"),
		"no cue":             telegraphFixture(t, "SINGLE", nil, nil, nil, nil, nil),
		"no cue2":            telegraphFixture(t, "CIRCLE", m(2.5), nil, nil, nil, nil),
	} {
		t.Run(name, func(t *testing.T) { mustPass(t, f.run(ExtraSkillTelegraph)) })
	}
}

func TestSkillTelegraphRejected(t *testing.T) {
	m := func(v float64) any { return v }
	cases := map[string]struct {
		f    *fixture
		want string
	}{
		"circle cue on a sector":  {telegraphFixture(t, "SECTOR", m(6), nil, nil, int64(90), "fx_telegraph_circle"), "SECTOR"},
		"sector cue on a circle":  {telegraphFixture(t, "CIRCLE", m(2.5), nil, nil, nil, "fx_telegraph_sector"), "CIRCLE"},
		"line cue on a circle":    {telegraphFixture(t, "CIRCLE", m(2.5), nil, nil, nil, "fx_telegraph_line"), "CIRCLE"},
		"sector cue on single":    {telegraphFixture(t, "SINGLE", nil, nil, nil, nil, "fx_telegraph_sector"), "SINGLE"},
		"circle without radius":   {telegraphFixture(t, "CIRCLE", nil, nil, nil, nil, "fx_telegraph_circle"), "radius"},
		"sector without angle":    {telegraphFixture(t, "SECTOR", m(6), nil, nil, nil, "fx_telegraph_sector"), "angle"},
		"line without width":      {telegraphFixture(t, "RECT", nil, m(8), nil, nil, "fx_telegraph_line"), "width"},
		"line cue on LINE shape":  {telegraphFixture(t, "LINE", nil, m(8), m(2), nil, "fx_telegraph_line"), "LINE"},
		"unknown telegraph entry": {telegraphFixture(t, "CIRCLE", m(2.5), nil, nil, nil, "fx_telegraph_hexagon"), "fx_telegraph_hexagon"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			id := rowID(c.f.context().Snap.TableRows("skill/skills")[0])
			mustFail(t, c.f.run(ExtraSkillTelegraph), ExtraSkillTelegraph, "skill/skills", id, c.want)
		})
	}
}

// DEC-2026-145: a skill whose windup reaches the threshold (read from the
// skill parameter set, not the code) or that leaves a lasting area must name
// a warning; a short single-target skill may go without.
func windupFixture(t *testing.T, thresholdMs, windupMs int64, hitTiming string, asset any) *fixture {
	f := telegraphFixture(t, "CIRCLE", 2.5, nil, nil, nil, asset)
	f.paramSet("skill", "SKILL-SKILLS-V1", map[string]any{
		"telegraph.windup_min_ms": p("_ms", thresholdMs),
	})
	r := f.row("skill/skills", 0)
	r["windup_ms"], r["hit_timing"] = windupMs, hitTiming
	return f
}

func TestSkillTelegraphOptionalWhenShort(t *testing.T) {
	mustPass(t, windupFixture(t, 250, 200, "ON_COMMIT", nil).run(ExtraSkillTelegraph))
	mustPass(t, windupFixture(t, 250, 0, "ON_COMMIT", nil).run(ExtraSkillTelegraph))
	mustPass(t, windupFixture(t, 250, 650, "ON_COMMIT", "fx_telegraph_circle").run(ExtraSkillTelegraph))
}

func TestSkillTelegraphRequiredWhenHeavyOrArea(t *testing.T) {
	cases := map[string]*fixture{
		"windup at threshold":    windupFixture(t, 250, 250, "ON_COMMIT", nil),
		"windup above threshold": windupFixture(t, 250, 650, "ON_COMMIT", nil),
		"threshold from config":  windupFixture(t, 100, 150, "ON_COMMIT", nil),
		"lasting area":           windupFixture(t, 250, 0, "PER_TICK", nil),
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			id := rowID(f.context().Snap.TableRows("skill/skills")[0])
			mustFail(t, f.run(ExtraSkillTelegraph), ExtraSkillTelegraph, "skill/skills", id, "telegraph_asset")
		})
	}
}

// The two F01 skills still name VFX_… telegraph assets: a warning that points
// at P1-F03, not a blocking failure and not silence.
func TestSkillTelegraphLegacyAssetWarns(t *testing.T) {
	f := telegraphFixture(t, "CIRCLE", 2.5, nil, nil, nil, "VFX_QMJQ2_TELEGRAPH_GROUND_V001")
	fs := f.run(ExtraSkillTelegraph)
	mustPass(t, fs)
	mustWarn(t, fs, ExtraSkillTelegraph, "VFX_QMJQ2_TELEGRAPH_GROUND_V001", "P1-F03", "fx_telegraph_")
}

func mustWarn(t *testing.T, fs []Finding, id string, want ...string) {
	t.Helper()
	for _, f := range fs {
		if f.Blocking || f.Check != id {
			continue
		}
		s := f.String()
		ok := true
		for _, w := range want {
			ok = ok && strings.Contains(s, w)
		}
		if ok {
			return
		}
	}
	t.Fatalf("no non-blocking %s finding containing %q in:\n%s", id, want, findingsText(fs))
}

// ---- stage scope list ----

func scopeFixture(t *testing.T) (*fixture, Scope) {
	f := newFixture(t).use("skill/skills", "monster/monster_templates", "world/maps", "world/spawn_groups")
	sk := f.row("skill/skills", 0)
	sk["class_owner"], sk["monster_owner"] = "cls_a", nil
	mon := f.row("monster/monster_templates", 0)
	s := Scope{
		Stage:    "PX",
		Classes:  []string{"cls_a"},
		Monsters: []string{str(mon, "id")},
		Skills:   []string{str(sk, "id")},
	}
	return f, s
}

func runScope(f *fixture, s *Scope, id string) []Finding {
	f.t.Helper()
	ctx := f.context()
	ctx.Scope = s
	c, _ := Default().Get(id)
	return c.Run(ctx)
}

func TestStageScopeRejected(t *testing.T) {
	cases := map[string]struct {
		edit func(*Scope)
		want []string
	}{
		"skill not in the table":   {func(s *Scope) { s.Skills = append(s.Skills, "no_such_skill") }, []string{"skill/skills", "no_such_skill", "not found"}},
		"monster not in the table": {func(s *Scope) { s.Monsters = append(s.Monsters, "no_such_mon") }, []string{"monster/monster_templates", "no_such_mon", "not found"}},
		"map without a config row": {func(s *Scope) {
			s.Maps = []ScopeMap{{ID: "no_such_map", NavmeshVersion: 1, BakeContentHash: strings.Repeat("a", 64)}}
		}, []string{"world/maps", "no_such_map", "not found"}},
		"duplicate skill":               {func(s *Scope) { s.Skills = append(s.Skills, s.Skills[0]) }, []string{"skill/skills", "duplicate"}},
		"skill of a class out of scope": {func(s *Scope) { s.Classes = []string{"cls_b"} }, []string{"skill/skills", "class_owner", "cls_a"}},
		"bad resource id":               {func(s *Scope) { s.Resources = []string{"not-a-resource"} }, []string{"resources", "not-a-resource"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f, s := scopeFixture(t)
			c.edit(&s)
			mustFail(t, runScope(f, &s, ExtraStageScope), ExtraStageScope, c.want...)
		})
	}
}

// A dev_only pool (the dev training spot's) is not stage content: it may
// name monsters outside the stage scope list; a formal pool may not.
func TestStageScopeDevOnlyPoolMonster(t *testing.T) {
	run := func(devOnly bool) string {
		f, s := scopeFixture(t)
		p := f.row("world/spawn_groups", 0)
		s.Maps = []ScopeMap{{ID: str(p, "map_id"), NavmeshVersion: 1, BakeContentHash: strings.Repeat("a", 64)}}
		p["monster_pool"] = []any{"mdev"}
		if devOnly {
			p["tags"], p["environment_scope"] = []any{"dev_only"}, []any{"dev", "test"}
		}
		var out []string
		for _, fd := range runScope(f, &s, ExtraStageScope) {
			out = append(out, fd.String())
		}
		return strings.Join(out, "\n")
	}
	if got := run(false); !strings.Contains(got, "/monster_pool") {
		t.Fatalf("a formal pool naming an out-of-scope monster passed:\n%s", got)
	}
	if got := run(true); strings.Contains(got, "/monster_pool") {
		t.Fatalf("a dev_only pool was held to the stage scope monsters:\n%s", got)
	}
}

func TestStageScopePasses(t *testing.T) {
	f, s := scopeFixture(t)
	mustPass(t, runScope(f, &s, ExtraStageScope))
}

func TestStageScopeDisabledWithoutScope(t *testing.T) {
	c, _ := Default().Get(ExtraStageScope)
	ctx := newFixture(t).use("skill/skills").context()
	if c.Requires(ctx) == "" {
		t.Fatal("scope check enabled without a scope list")
	}
}

// The repository's own list must load and be consistent with the data.
func TestRepositoryScopeList(t *testing.T) {
	s, err := LoadScope(repoSchema)
	if err != nil || s == nil {
		t.Fatalf("stage scope list: %v (nil=%v)", err, s == nil)
	}
	if s.Stage != "P1" || len(s.Maps) == 0 || len(s.Monsters) != 4 || len(s.Skills) == 0 || len(s.Resources) == 0 {
		t.Fatalf("scope %+v", s)
	}
}

// ---- resources and the report of what lies outside ----

func TestScopedTextChecksOnlyScopeObjects(t *testing.T) {
	f, s := scopeFixture(t)
	s.Resources = nil // the in-scope skill's icon is not in the stage resource list
	ctx := f.context()
	ctx.Scope, ctx.Text = &s, ScopeTextCatalog(&s)
	fs := checkText(ctx)
	id := s.Skills[0]
	mustFail(t, fs, "CFG-CHK-011", "skill/skills", id, "resource")
	for _, x := range fs {
		if strings.Contains(x.String(), "monster/monster_templates") && !strings.Contains(x.String(), s.Monsters[0]) {
			t.Fatalf("out-of-scope row checked: %s", x)
		}
	}
	if ctx.Text.Keys != nil {
		t.Fatal("scope catalog must not claim to know the localization keys")
	}
}

func TestScopeReportsNoDataNotPass(t *testing.T) {
	f, s := scopeFixture(t)
	reg, tg, sm := repo(t)
	snap, issues := f.build()
	rep := Default().Run(&Context{Snap: snap, Schemas: reg, Targets: tg, StateMachines: sm, Scope: &s}, issues)
	for _, id := range []string{"CFG-CHK-002", "CFG-CHK-005", "CFG-CHK-009"} {
		l := line(rep, id)
		if len(l.NoData) == 0 {
			t.Fatalf("%s reports nothing outside the scope: %+v", id, l)
		}
		if l.Outcome() == "通过" {
			t.Fatalf("%s shows plain pass with objects outside scope", id)
		}
	}
}

// ---- map bake product pinned to navmesh version and hash ----

func bakeScope(t *testing.T, set *mapsrc.Set, id string) ScopeMap {
	t.Helper()
	m, _ := set.Map(id)
	src, err := os.ReadFile(m.File)
	if err != nil {
		t.Fatal(err)
	}
	res, err := mapbake.Bake(src, mapbake.Rules{})
	if err != nil {
		t.Fatal(err)
	}
	return ScopeMap{ID: id, NavmeshVersion: m.NavmeshVersion, BakeContentHash: contentHashOf(t, res.Bake)}
}

func runBake(t *testing.T, set *mapsrc.Set, sm ScopeMap) []Finding {
	t.Helper()
	f := mapFixture(t)
	ctx := f.context()
	ctx.Maps, ctx.Scope = set, &Scope{Maps: []ScopeMap{sm}}
	c, _ := Default().Get(ExtraMapBake)
	if r := c.Requires(ctx); r != "" {
		t.Fatalf("map bake check disabled: %s", r)
	}
	return c.Run(ctx)
}

func TestMapBakePinnedHash(t *testing.T) {
	set := mapSet(t, nil)
	sm := bakeScope(t, set, "fx_square")
	mustPass(t, runBake(t, set, sm))

	bad := sm
	bad.BakeContentHash = strings.Repeat("0", 64)
	mustFail(t, runBake(t, set, bad), ExtraMapBake, "fx_square", "bake_content_hash")

	old := sm
	old.NavmeshVersion = sm.NavmeshVersion + 1
	mustFail(t, runBake(t, set, old), ExtraMapBake, "fx_square", "navmesh_version")
}

// Geometry edited, navmesh_version and the pin left alone: rejected.
func TestMapBakeGeometryChangedWithoutBump(t *testing.T) {
	sm := bakeScope(t, mapSet(t, nil), "fx_square")
	set := mapSet(t, func(s string) string {
		return strings.Replace(s, "[[8, 4], [12, 4], [12, 10], [8, 10]]", "[[8, 4], [12, 4], [12, 9], [8, 9]]", 1)
	})
	mustFail(t, runBake(t, set, sm), ExtraMapBake, "fx_square", "bake_content_hash")
}

// A bake problem of the map tool (DEC-2026-111: spawn and respawn points
// reach each other) surfaces in data-check, naming the object.
func TestMapBakeIssuesSurface(t *testing.T) {
	sm := bakeScope(t, mapSet(t, nil), "fx_square")
	set := mapSet(t, func(s string) string {
		return strings.Replace(s, "blockers:", "blockers:\n  - {id: blk_split, polygon: [[0, 12], [20, 12], [20, 13], [0, 13]]}", 1)
	})
	mustFail(t, runBake(t, set, sm), ExtraMapBake, "fx_square", "pool_a")
}

func contentHashOf(t *testing.T, bake []byte) string {
	t.Helper()
	var v struct {
		Hash string `json:"content_hash"`
	}
	if err := json.Unmarshal(bake, &v); err != nil || v.Hash == "" {
		t.Fatalf("bake product has no content_hash: %v", err)
	}
	return v.Hash
}

// P2-D18: CFG-X-MAP-BAKE bakes with the footprint table next to the map
// sources, so a prop whose art the table lists is a blocker in the pinned
// product (the same bytes make maps and the game server produce).
func TestMapBakeSolidProps(t *testing.T) {
	const art = "ENV_W01CAMP_CAMPFIRE_LANDMARK_V001"
	table := []byte("format_version: 1\nfootprints:\n  - {art_id: " + art + ", shape: rect, size_m: [2, 2]}\n")
	set := mapSet(t, func(s string) string {
		return strings.Replace(s, "probe_segments:", "props:\n  - {id: fire, art_id: "+art+", x_m: 17, y_m: 8}\nprobe_segments:", 1)
	})
	set.Footprints = table
	m, _ := set.Map("fx_square")
	src, err := os.ReadFile(m.File)
	if err != nil {
		t.Fatal(err)
	}
	fp, err := mapbake.ParseFootprints(table)
	if err != nil {
		t.Fatal(err)
	}
	solid, err := mapbake.Bake(src, mapbake.Rules{Footprints: fp})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(solid.Bake), `"prop:fire"`) {
		t.Fatal("the solid bake has no prop:fire blocker")
	}
	sm := ScopeMap{ID: "fx_square", NavmeshVersion: m.NavmeshVersion, BakeContentHash: contentHashOf(t, solid.Bake)}
	mustPass(t, runBake(t, set, sm))
	set.Footprints = []byte("format_version: 1\nfootprints:\n  - {art_id: " + art + ", shape: blob}\n")
	mustFail(t, runBake(t, set, sm), ExtraMapBake, "fx_square", "footprint")
}

// ISS-160①: telegraph_asset accepts a lowercase fx_ registry entry (or the
// old resource ID until P1-F03) and rejects anything else.
func TestTelegraphAssetSchemaAcceptsFxEntries(t *testing.T) {
	issuesFor := func(asset string) []string {
		f := telegraphFixture(t, "CIRCLE", 2.5, nil, nil, nil, asset)
		_, issues := f.build()
		var out []string
		for _, is := range issues {
			if strings.Contains(is.Path, "telegraph_asset") {
				out = append(out, is.Message)
			}
		}
		return out
	}
	for _, ok := range []string{"fx_telegraph_circle", "fx_telegraph_sector", "VFX_QMJQ2_TELEGRAPH_GROUND_V001"} {
		if got := issuesFor(ok); len(got) > 0 {
			t.Errorf("%s rejected: %v", ok, got)
		}
	}
	for _, bad := range []string{"Fx_Telegraph_Circle", "fx-telegraph-circle", "fx_", "telegraph_circle", "FX_TELEGRAPH_CIRCLE"} {
		if got := issuesFor(bad); len(got) == 0 {
			t.Errorf("%s accepted", bad)
		}
	}
}
