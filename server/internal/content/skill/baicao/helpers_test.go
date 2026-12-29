package baicao_test

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/content/skill/baicao"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// Alchemist identifiers the tests drive (configuration row IDs, not
// numbers: every number below is read from data/config).
const (
	class          = "bcd"
	manualDu       = "bcd_du"
	manualHui      = "bcd_hui"
	statusPoison   = api.StatusID("poison_dot")
	statusAntiHeal = api.StatusID("anti_heal")
	statusField    = api.StatusID("in_poison_field")
	statusSlow     = api.StatusID("slow")
	rowPoison      = api.EffectID("bcd_du_lianqi")
	rowField       = api.EffectID("bcd_a1_poison_field")
)

// The eight alchemist skills (02_requirements/04 §7.2).
var allSkills = []api.SkillID{"bcd_a0", "bcd_a1", "bcd_a2", "bcd_a3", "bcd_d1", "bcd_d2", "bcd_h1", "bcd_h2"}

// registry is the package's modules plus extra test modules.
func registry(t *testing.T, extra map[api.BehaviorID]api.SkillBehavior) *api.Registry {
	t.Helper()
	reg := api.NewRegistry()
	if err := baicao.Register(reg); err != nil {
		t.Fatalf("Register: %v", err)
	}
	for k, b := range extra {
		if err := reg.RegisterSkill(k, b); err != nil {
			t.Fatalf("register test module %s: %v", k, err)
		}
	}
	return reg
}

// fixture is a flat arena with the alchemist modules.
func fixture(t *testing.T, terrain *combattest.Terrain) combattest.Fixture {
	t.Helper()
	return combattest.New(t, combattest.Options{Registry: registry(t, nil), Terrain: terrain})
}

// origin is where casters stand; dummies stand east of it (facing 0).
var origin = api.Vec2{X: 50_000, Y: 50_000}

func east(d num.Millimetres) api.Vec2  { return api.Vec2{X: origin.X + d, Y: origin.Y} }
func north(d num.Millimetres) api.Vec2 { return api.Vec2{X: origin.X, Y: origin.Y + d} }

// bigHP keeps a dummy alive for a whole test.
const bigHP = 1 << 40

// caster builds an alchemist of manual at node (0: the lowest) with the
// given skills on the bar.
func caster(f combattest.Fixture, manual string, node build.Node, skills ...api.SkillID) api.EntityID {
	return f.Caster(combattest.CasterSpec{Class: class, Manual: manual, Node: node, Skills: skills, At: origin})
}

func dummy(f combattest.Fixture, at api.Vec2) api.EntityID {
	return f.Dummy(combattest.DummySpec{HPMax: bigHP, At: at})
}

// hitsBy are the settled hits of src with skill (empty: any skill).
func hitsBy(f combattest.Fixture, src api.EntityID, skill api.SkillID) []combattest.Hit {
	var out []combattest.Hit
	for _, h := range f.Hits() {
		if h.Source == src && (skill == "" || h.Ref.Skill == skill) {
			out = append(out, h)
		}
	}
	return out
}

// modsOf is a hit's single-hit modifier rows by use.
func modsOf(h combattest.Hit, use api.HitModUse) []api.EffectID {
	var out []api.EffectID
	for _, m := range h.Report.Mods {
		if m.Use == use {
			out = append(out, m.Effect)
		}
	}
	return out
}

// coefOf is the coefficient (fixed point) a hit settled at the skill
// coefficient step: its value over the attack sample (05 §4.4). Damage over
// time ticks carry no BaseCoefficient, so the step is the common reading.
func coefOf(t *testing.T, h combattest.Hit) int64 {
	t.Helper()
	var a, c float64
	for _, s := range h.Report.Hit.Steps {
		switch s.Step {
		case combat.StepAttackSample:
			a = s.Value
		case combat.StepSkillCoefficient:
			c = s.Value
		}
	}
	if a <= 0 {
		t.Fatalf("hit without an attack sample: %+v", h.Report.Hit.Steps)
	}
	return int64(math.Round(c / a * float64(num.RatioScale)))
}

// refusals records the fixture's fatal reports instead of failing, so a
// test can assert that a cast is refused.
type refusals struct {
	testing.TB
	msgs []string
}

func (r *refusals) Fatalf(format string, a ...any) {
	r.msgs = append(r.msgs, fmt.Sprintf(format, a...))
}
func (r *refusals) Helper() {}

// castAt waits for skill's cooldown, casts it, then runs the ticks up to
// and including its commit.
func castAt(t *testing.T, f combattest.Fixture, me api.EntityID, skill api.SkillID, aim combattest.Aim) {
	t.Helper()
	if wait := f.CooldownEnd(me, skill) - f.Now(); wait > 0 {
		f.Advance(wait)
	}
	f.Cast(me, skill, aim)
	f.Advance(max(configRow(t, string(skill)).ms(t, "commit_at_ms"), tick(t)))
}

// basicHit swings 丹火 at target once it is ready and settles it.
func basicHit(t *testing.T, f combattest.Fixture, me, target api.EntityID) {
	t.Helper()
	castAt(t, f, me, "bcd_a0", combattest.Aim{Target: target})
}

// ally is a second alchemist (a friendly player) at at.
func ally(f combattest.Fixture, at api.Vec2) api.EntityID {
	return f.Caster(combattest.CasterSpec{Class: class, Manual: manualHui, At: at})
}

// maxHP is e's current HP_MAX.
func maxHP(f combattest.Fixture, e api.EntityID) int64 { return f.Stat(e, attr.StatHPMax) }

// poison puts n layers of 毒蚀 from src on target (the node's row, as 丹火
// in the fog applies it).
func poison(f combattest.Fixture, src, target api.EntityID, n int) {
	for range n {
		f.ApplyEffect(src, target, rowPoison)
	}
}

// --- configuration rows -------------------------------------------------

// row is one configuration row's scalar fields as written in the YAML.
type row map[string]string

var (
	rowsOnce sync.Once
	rowsByID map[string]row
	rowsErr  error
)

// configRow reads one row of skill/skills.yaml, effects.yaml or
// status.yaml by ID (the fixture loads the same files).
func configRow(t *testing.T, id string) row {
	t.Helper()
	rowsOnce.Do(func() {
		rowsByID = map[string]row{}
		for _, name := range []string{"skills.yaml", "effects.yaml", "status.yaml"} {
			if err := readRows(filepath.Join(configDir(), "skill", name), rowsByID); err != nil {
				rowsErr = err
				return
			}
		}
	})
	if rowsErr != nil {
		t.Fatalf("config: %v", rowsErr)
	}
	r, ok := rowsByID[id]
	if !ok {
		t.Fatalf("config: no row %s", id)
	}
	return r
}

func configDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..", "data", "config")
}

func readRows(path string, out map[string]row) error {
	fh, err := os.Open(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	var cur row
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, " #"); i >= 0 {
			line = line[:i]
		}
		if id, ok := strings.CutPrefix(line, "- id: "); ok {
			cur = row{}
			out[strings.TrimSpace(id)] = cur
			continue
		}
		if cur == nil || !strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "   ") {
			continue
		}
		if k, v, ok := strings.Cut(strings.TrimSpace(line), ":"); ok {
			cur[k] = strings.TrimSpace(v)
		}
	}
	return sc.Err()
}

func (r row) i64(t *testing.T, k string) int64 {
	t.Helper()
	v, err := strconv.ParseInt(r[k], 10, 64)
	if err != nil {
		t.Fatalf("config field %s=%q: %v", k, r[k], err)
	}
	return v
}

// mm is a metres field in millimetres.
func (r row) mm(t *testing.T, k string) num.Millimetres {
	t.Helper()
	f, err := strconv.ParseFloat(r[k], 64)
	if err != nil {
		t.Fatalf("config field %s=%q: %v", k, r[k], err)
	}
	return num.Millimetres(f*1000 + 0.5)
}

func (r row) ms(t *testing.T, k string) num.Millis { return num.Millis(r.i64(t, k)) }

// paramLine is the raw value of key in a parameter set file (relative to
// data/config), written `key: {type: …, value: V}`.
func paramLine(t *testing.T, file, key string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(configDir(), file))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), key+":"); ok {
			_, v, _ := strings.Cut(rest, "value:")
			return strings.TrimSuffix(strings.TrimSpace(v), "}")
		}
	}
	t.Fatalf("%s not found in %s", key, file)
	return ""
}

func param(t *testing.T, file, key string) int64 {
	t.Helper()
	v := strings.TrimSpace(paramLine(t, file, key))
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		t.Fatalf("%s %q: %v", key, v, err)
	}
	return n
}

// tick is one loop tick (world_runtime.tick_hz).
func tick(t *testing.T) num.Millis {
	t.Helper()
	return num.Millis(1000 / param(t, "world/params/WORLD-RUNTIME-V1.yaml", "world_runtime.tick_hz"))
}

// topNode is the highest realm node of realm (炼气 lianqi, 筑基 zhuji).
func topNode(t *testing.T, realm string) build.Node {
	t.Helper()
	rows := map[string]row{}
	if err := readRows(filepath.Join(configDir(), "realm", "realm_nodes.yaml"), rows); err != nil {
		t.Fatal(err)
	}
	var top int64
	for _, r := range rows {
		if r["realm_id"] != realm {
			continue
		}
		n, err := strconv.ParseInt(r["node_id"], 10, 64)
		if err != nil {
			t.Fatalf("node_id %q: %v", r["node_id"], err)
		}
		top = max(top, n)
	}
	if top == 0 {
		t.Fatalf("no %s node", realm)
	}
	return build.Node(top)
}
