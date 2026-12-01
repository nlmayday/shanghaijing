package qingming_test

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/content/skill/qingming"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/combattest"
)

// Swordsman identifiers the tests drive (configuration row IDs, not
// numbers: every number below is read from data/config).
const (
	manualSha  = "qmj_sha"
	manualQing = "qmj_qing"
	statusFlaw = api.StatusID("flaw")
	statusQi   = api.StatusID("sword_qi")
)

// The eight swordsman skills (02_requirements/04 §5.2).
var allSkills = []api.SkillID{"qmj_a0", "qmj_a1", "qmj_a2", "qmj_a3", "qmj_s1", "qmj_s2", "qmj_q1", "qmj_q2"}

// registry is the package's modules, registered once per test.
func registry(t *testing.T) *api.Registry {
	t.Helper()
	reg := api.NewRegistry()
	if err := qingming.Register(reg); err != nil {
		t.Fatalf("Register: %v", err)
	}
	return reg
}

// fixture is a flat arena with the swordsman modules.
func fixture(t *testing.T, terrain *combattest.Terrain) combattest.Fixture {
	t.Helper()
	return combattest.New(t, combattest.Options{Registry: registry(t), Terrain: terrain})
}

// origin is where casters stand; dummies stand east of it (facing 0).
var origin = api.Vec2{X: 50_000, Y: 50_000}

func east(d num.Millimetres) api.Vec2  { return api.Vec2{X: origin.X + d, Y: origin.Y} }
func west(d num.Millimetres) api.Vec2  { return api.Vec2{X: origin.X - d, Y: origin.Y} }
func north(d num.Millimetres) api.Vec2 { return api.Vec2{X: origin.X, Y: origin.Y + d} }

// bigHP keeps a dummy alive for a whole test.
const bigHP = 1 << 40

// caster builds a swordsman of manual at the first lianqi-free default node
// with the given skills on the bar.
func caster(f combattest.Fixture, manual string, skills ...api.SkillID) api.EntityID {
	return f.Caster(combattest.CasterSpec{Class: "qmj", Manual: manual, Skills: skills, At: origin})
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

// applied are the combat.effect.applied events of effect on subject.
func applied(f combattest.Fixture, subject api.EntityID, effect api.EffectID) []combattest.Event {
	var out []combattest.Event
	for _, e := range f.Events() {
		if e.Event.Name == "combat.effect.applied" && e.Event.Subject == subject && e.Event.Ref.Effect == effect {
			out = append(out, e)
		}
	}
	return out
}

// refusals records the fixture's fatal reports instead of failing, so a
// test can assert that a cast is refused (the fixture reports a refused
// cast through Fatalf and returns).
type refusals struct {
	testing.TB
	msgs []string
}

func (r *refusals) Fatalf(format string, a ...any) {
	r.msgs = append(r.msgs, fmt.Sprintf(format, a...))
}
func (r *refusals) Helper() {}

// --- configuration rows -------------------------------------------------

// row is one configuration row's scalar fields as written in the YAML.
type row map[string]string

var (
	rowsOnce sync.Once
	rowsByID map[string]row
	rowsErr  error
)

// configRow reads one row of skill/skills.yaml or skill/effects.yaml by
// ID (a line reader for the flat scalar fields the tests compare; the
// fixture loads the same files).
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
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if ok {
			cur[k] = strings.TrimSpace(v)
		}
	}
	return sc.Err()
}

// i64 is an integer field.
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

// param reads an integer parameter of a parameter set file (relative to
// data/config), written `key: {type: …, value: N}`.
func param(t *testing.T, file, key string) int64 {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(configDir(), file))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), key+":"); ok {
			_, v, _ := strings.Cut(rest, "value:")
			n, err := strconv.ParseInt(strings.Trim(strings.TrimSpace(v), "}"), 10, 64)
			if err != nil {
				t.Fatalf("%s %q: %v", key, v, err)
			}
			return n
		}
	}
	t.Fatalf("%s not found in %s", key, file)
	return 0
}

// tick is one loop tick (world_runtime.tick_hz).
func tick(t *testing.T) num.Millis {
	t.Helper()
	return num.Millis(1000 / param(t, "world/params/WORLD-RUNTIME-V1.yaml", "world_runtime.tick_hz"))
}

// pveWindow is the PVE out-of-combat window (out_of_combat_ms.pve).
func pveWindow(t *testing.T) num.Millis {
	t.Helper()
	return num.Millis(param(t, "combat/params/COMBAT-COMBAT-RULES-V1.yaml", "out_of_combat_ms.pve"))
}

// basicHit waits for the basic attack to be ready, swings it at target and
// runs the ticks up to the one that settles it (its windup, DEC-2026-148⑥);
// a skill cast next cuts its recovery short (DEC-2026-150).
func basicHit(t *testing.T, f combattest.Fixture, me, target api.EntityID) {
	t.Helper()
	if wait := f.CooldownEnd(me, "qmj_a0") - f.Now(); wait > 0 {
		f.Advance(wait)
	}
	f.Cast(me, "qmj_a0", combattest.Aim{Target: target})
	f.Advance(max(configRow(t, "qmj_a0").ms(t, "commit_at_ms"), tick(t)))
}

// formFlaw swings basic attacks at target until it carries 破绽, at most
// the node's hit count; it fails the test if none forms.
func formFlaw(t *testing.T, f combattest.Fixture, me, target api.EntityID) {
	t.Helper()
	need := int(configRow(t, "qmj_sha_lianqi").i64(t, "flat_value"))
	for range need {
		if f.Stacks(target, statusFlaw) > 0 {
			return
		}
		basicHit(t, f, me, target)
	}
	if f.Stacks(target, statusFlaw) == 0 {
		t.Fatalf("no 破绽 after %d basic hits", need)
	}
}

// castAt casts skill, then runs the ticks up to and including its commit.
func castAt(t *testing.T, f combattest.Fixture, me api.EntityID, skill api.SkillID, aim combattest.Aim) {
	t.Helper()
	if wait := f.CooldownEnd(me, skill) - f.Now(); wait > 0 {
		f.Advance(wait)
	}
	f.Cast(me, skill, aim)
	f.Advance(max(configRow(t, string(skill)).ms(t, "commit_at_ms"), tick(t)))
}
