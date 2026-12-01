package combattest

import (
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/goccy/go-yaml"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// caseFile is a saved test-range case (data/schema/testcase, P0-S08).
type caseFile struct {
	Kind   string `yaml:"kind"`
	ID     string `yaml:"id"`
	Config struct {
		ConfigHash     string `yaml:"config_hash"`
		FormulaVersion string `yaml:"formula_version"`
		OnMismatch     string `yaml:"on_mismatch"`
	} `yaml:"config"`
	Arena struct {
		SceneType string       `yaml:"scene_type"`
		Targets   []caseTarget `yaml:"targets"`
	} `yaml:"arena"`
	Loadout struct {
		Ref    string       `yaml:"ref"`
		Inline *loadoutFile `yaml:"inline"`
	} `yaml:"loadout"`
	Seed     uint64 `yaml:"seed"`
	Controls struct {
		ForceCrit        string `yaml:"force_crit"`
		Invulnerable     bool   `yaml:"invulnerable"`
		InfiniteResource bool   `yaml:"infinite_resource"`
		NoCooldown       bool   `yaml:"no_cooldown"`
	} `yaml:"controls"`
	Script struct {
		Actions  []caseAction `yaml:"actions"`
		Policy   string       `yaml:"policy"`
		Duration int64        `yaml:"duration_ms"`
	} `yaml:"script"`
	Expect []caseExpect `yaml:"expect"`
}

type caseTarget struct {
	Name       string `yaml:"name"`
	Kind       string `yaml:"kind"`
	MonsterID  string `yaml:"monster_id"`
	Node       int    `yaml:"node"`
	HP         int64  `yaml:"hp"`
	Def        int64  `yaml:"def"`
	FightsBack bool   `yaml:"fights_back"`
	Moves      bool   `yaml:"moves"`
	Distance   int64  `yaml:"distance_mm"`
}

type loadoutFile struct {
	ClassID   string   `yaml:"class_id"`
	Node      int      `yaml:"node"`
	ManualID  string   `yaml:"manual_id"`
	Bar       []string `yaml:"skill_bar"`
	Equipment []any    `yaml:"equipment"`
	Souls     []any    `yaml:"souls"`
	Standard  *struct {
		Band string `yaml:"band"`
	} `yaml:"standard_build"`
	Statuses []struct {
		StatusID string `yaml:"status_id"`
		Stacks   int    `yaml:"stacks"`
		Duration int64  `yaml:"duration_ms"`
	} `yaml:"statuses"`
}

type caseAction struct {
	At       int64  `yaml:"at_ms"`
	Op       string `yaml:"op"`
	SkillID  string `yaml:"skill_id"`
	Target   string `yaml:"target"`
	To       int64  `yaml:"to_mm"`
	StatusID string `yaml:"status_id"`
}

type caseSelect struct {
	Event  string `yaml:"event"`
	Index  int    `yaml:"index"`
	Target string `yaml:"target"`
	Field  string `yaml:"field"`
}

type caseExpect struct {
	Select        *caseSelect `yaml:"select"`
	EqualsFormula string      `yaml:"equals_formula"`
	Equals        *int64      `yaml:"equals"`
	Metric        string      `yaml:"metric"`
	Target        string      `yaml:"target"`
	Min           *float64    `yaml:"min"`
	Max           *float64    `yaml:"max"`
	Status        string      `yaml:"status"`
	Present       *bool       `yaml:"present"`
	At            *int64      `yaml:"at_ms"`
}

// run is one case in progress.
type run struct {
	f       *fixture
	c       caseFile
	me      api.EntityID
	names   map[string]api.EntityID
	start   num.Millis
	elapsed int64
}

// RunCase executes a saved test-range case file (P0-S08 format) and checks
// its expectations. Supported in P1: dummy and monster targets, loadouts
// by class, node, manual, bar and statuses, action scripts (cast, move,
// wait, apply_status), the invulnerable, infinite resource and no
// cooldown controls, and every expectation on damage settlements and
// statuses. The rest (mirrors, equipment, souls, standard builds,
// policies, forced crits, heals) fails the test naming the task that
// brings it.
func (f *fixture) RunCase(path string) {
	f.tb.Helper()
	var c caseFile
	f.readYAML(path, &c)
	if c.Kind != "testcase" {
		f.fatalf("%s: kind %q, want testcase", path, c.Kind)
	}
	f.checkVersions(path, &c)
	f.unsupportedCase(&c)
	if len(f.hits) > 0 || len(f.casts) > 0 {
		f.fatalf("RunCase needs a fresh fixture")
	}
	f.streams.seed = c.Seed
	r := &run{f: f, c: c, names: map[string]api.EntityID{}, start: f.at}
	r.me = f.Caster(r.loadout(path))
	f.controls(r.me, &c)
	for _, t := range c.Arena.Targets {
		r.names[t.Name] = r.target(t)
	}
	for _, s := range r.c.Loadout.Inline.Statuses {
		me := f.ent(r.me)
		if err := f.sc.ApplyStatus(f.cur(), me, me, s.StatusID, s.Stacks, num.Millis(s.Duration)); err != nil {
			f.fatalf("loadout status %s: %v", s.StatusID, err)
		}
	}
	r.script()
	for _, e := range c.Expect {
		if e.At == nil {
			r.expect(e)
		}
	}
}

func (f *fixture) readYAML(path string, v any) {
	f.tb.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		f.fatalf("%v", err)
	}
	if err := yaml.Unmarshal(b, v); err != nil {
		f.fatalf("%s: %v", path, err)
	}
}

// checkVersions compares the case's configuration hash and formula
// version with the run's: on_mismatch warn logs, fail fails.
func (f *fixture) checkVersions(path string, c *caseFile) {
	f.tb.Helper()
	hash, fv := f.env.src.Hash(), f.env.bundle.Combat.Params.FormulaVersion
	if c.Config.ConfigHash == hash && c.Config.FormulaVersion == fv {
		return
	}
	if c.Config.OnMismatch == "fail" {
		f.fatalf("%s: written for config %s / %s, running %s / %s", path, c.Config.ConfigHash, c.Config.FormulaVersion, hash, fv)
	}
	f.tb.Logf("combattest: %s: written for config %s / %s, running %s / %s", path, c.Config.ConfigHash, c.Config.FormulaVersion, hash, fv)
}

func (f *fixture) unsupportedCase(c *caseFile) {
	f.tb.Helper()
	switch {
	case c.Arena.SceneType != string(combat.ScenePVE):
		f.fatalf("scene type %s: scene switching arrives with TR-04 (P4)", c.Arena.SceneType)
	case c.Controls.ForceCrit != "":
		f.fatalf("force_crit arrives with TR-21 (P1-A20)")
	case c.Script.Policy != "":
		f.fatalf("policy scripts arrive with TR-24")
	}
}

func (r *run) loadout(path string) CasterSpec {
	f := r.f
	f.tb.Helper()
	lo := r.c.Loadout.Inline
	if lo == nil {
		lo = &loadoutFile{}
		f.readYAML(filepath.Join(filepath.Dir(path), r.c.Loadout.Ref), lo)
	}
	switch {
	case len(lo.Equipment) > 0:
		f.fatalf("loadout equipment arrives with TR-07 (P2)")
	case len(lo.Souls) > 0:
		f.fatalf("loadout souls arrive with TR-08 (P3)")
	case lo.Standard != nil:
		f.fatalf("standard builds arrive with TR-05 (P3)")
	}
	spec := CasterSpec{Class: lo.ClassID, Node: build.Node(lo.Node), Manual: lo.ManualID}
	for _, s := range lo.Bar {
		spec.Skills = append(spec.Skills, api.SkillID(s))
	}
	r.c.Loadout.Inline = lo
	return spec
}

func (f *fixture) controls(me api.EntityID, c *caseFile) {
	e := f.ent(me)
	if c.Controls.Invulnerable {
		f.sc.SetInvincible(e, gmSession, true)
	}
	if c.Controls.InfiniteResource {
		f.after = append(f.after, func() {
			if mp, _ := e.Stats.Get(attr.StatMPMax); mp > 0 {
				e.Combat.MP = mp
			}
		})
	}
	if c.Controls.NoCooldown {
		f.after = append(f.after, func() { f.sc.ClearCooldowns(f.cur(), e) })
	}
}

func (r *run) target(t caseTarget) api.EntityID {
	f := r.f
	at := api.Vec2{X: num.Millimetres(t.Distance)}
	switch t.Kind {
	case "dummy":
		node := f.node
		if t.Node > 0 {
			f.node = build.Node(t.Node)
		}
		id := f.Dummy(DummySpec{HPMax: t.HP, Defense: t.Def, FightsBack: t.FightsBack, Moves: t.Moves, At: at})
		f.node = node
		return id
	case "monster":
		return f.Monster(t.MonsterID, at)
	}
	f.fatalf("target kind %s: mirrors arrive with TR-03 (P4)", t.Kind)
	return 0
}

// step is one timed thing of the script: an action or a status check.
type step struct {
	at     int64
	action *caseAction
	expect *caseExpect
}

func (r *run) script() {
	var steps []step
	for i := range r.c.Script.Actions {
		steps = append(steps, step{at: r.c.Script.Actions[i].At, action: &r.c.Script.Actions[i]})
	}
	for i := range r.c.Expect {
		if r.c.Expect[i].At != nil {
			steps = append(steps, step{at: *r.c.Expect[i].At, expect: &r.c.Expect[i]})
		}
	}
	slices.SortStableFunc(steps, func(a, b step) int { return int(a.at - b.at) })
	for _, s := range steps {
		if s.at > r.elapsed {
			r.f.Advance(num.Millis(s.at - r.elapsed))
			r.elapsed = s.at
		}
		if s.action != nil {
			r.act(s.action)
		} else {
			r.expect(*s.expect)
		}
	}
}

func (r *run) name(n string) api.EntityID {
	id, ok := r.names[n]
	if !ok {
		r.f.fatalf("no target named %q", n)
	}
	return id
}

func (r *run) act(a *caseAction) {
	f := r.f
	switch a.Op {
	case "cast":
		aim := Aim{}
		if a.Target != "" {
			aim.Target = r.name(a.Target)
			aim.Facing = facingTo(f.Position(r.me), f.Position(aim.Target))
		}
		f.Cast(r.me, api.SkillID(a.SkillID), aim)
	case "move":
		f.Move(r.me, api.Vec2{X: num.Millimetres(a.To)})
	case "apply_status":
		tgt := r.me
		if a.Target != "" {
			tgt = r.name(a.Target)
		}
		if err := f.sc.ApplyStatus(f.cur(), f.ent(r.me), f.ent(tgt), a.StatusID, 1, 0); err != nil {
			f.fatalf("apply_status %s: %v", a.StatusID, err)
		}
	case "wait":
	default:
		f.fatalf("unknown op %q", a.Op)
	}
}

// facingTo is the direction from a to b in millidegrees.
func facingTo(a, b api.Vec2) api.Facing {
	deg := math.Atan2(float64(b.Y-a.Y), float64(b.X-a.X)) * 180 / math.Pi
	if deg < 0 {
		deg += 360
	}
	return api.Facing(int64(math.Round(deg*1000)) % 360_000)
}
