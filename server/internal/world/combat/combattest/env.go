package combattest

import (
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
)

// Configuration names the fixture reads besides the bound packages.
const (
	monsterTemplates = "monster/monster_templates"
	classesTable     = "class/classes"
	realmNodesTable  = "realm/realm_nodes"
)

// epoch is the fake clock's start (configuration effective times).
var epoch = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// env is one loaded configuration with everything a scene is built from;
// it is shared read-only by every fixture on the same directory.
type env struct {
	src     bind.Source
	bundle  bind.Bundle
	kit     bind.TimelineKit
	base    attrs.Base
	tpls    map[string]spawn.Template
	factory spawn.Factory
	session session.Rules
	aiRules ai.Rules
	rt      bind.WorldRuntime
	node    build.Node // the lowest realm node
	manuals map[build.ClassID]build.ManualID
}

var envs = struct {
	mu sync.Mutex
	m  map[string]*envOnce
}{m: map[string]*envOnce{}}

type envOnce struct {
	once sync.Once
	e    *env
	err  error
}

// repoData is the repository's data directory, found from this file.
func repoData() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..", "data")
}

// loadEnv loads (once per directory) the configuration under dir, its
// schemas from the sibling schema directory.
func loadEnv(dir string) (*env, error) {
	if dir == "" {
		dir = filepath.Join(repoData(), "config")
	}
	envs.mu.Lock()
	o, ok := envs.m[dir]
	if !ok {
		o = &envOnce{}
		envs.m[dir] = o
	}
	envs.mu.Unlock()
	o.once.Do(func() { o.e, o.err = buildEnv(dir) })
	return o.e, o.err
}

func buildEnv(dir string) (*env, error) {
	reg, err := schema.Load(filepath.Join(filepath.Dir(dir), "schema"))
	if err != nil {
		return nil, fmt.Errorf("combattest: schemas: %w", err)
	}
	snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(epoch)}).Load(dir)
	if err != nil {
		return nil, fmt.Errorf("combattest: configuration: %w", err)
	}
	e := &env{src: snap, bundle: bind.Bind(snap)}
	if e.kit, _, err = bind.Timeline(snap, e.bundle); err != nil {
		return nil, fmt.Errorf("combattest: %w", err)
	}
	if e.base, err = attrs.BaseFrom(snap, e.bundle); err != nil {
		return nil, fmt.Errorf("combattest: %w", err)
	}
	if e.tpls, err = spawn.TemplatesFrom(snap.ActiveRows(monsterTemplates)); err != nil {
		return nil, fmt.Errorf("combattest: %w", err)
	}
	mx, _, err := bind.Matrix(snap, e.bundle.Attr.Params)
	if err != nil {
		return nil, fmt.Errorf("combattest: %w", err)
	}
	e.factory = spawn.Factory{Matrix: mx, Realm: e.bundle.Realm.Params}
	if e.session, err = session.RulesFrom(snap); err != nil {
		return nil, fmt.Errorf("combattest: %w", err)
	}
	if e.rt, err = bind.BindWorldRuntime(snap); err != nil {
		return nil, fmt.Errorf("combattest: %w", err)
	}
	if e.aiRules, err = ai.RulesFromSource(snap, e.rt); err != nil {
		return nil, fmt.Errorf("combattest: %w", err)
	}
	e.readCharacters()
	return e, nil
}

// readCharacters reads the lowest node and each class's first manual (the
// world's own defaults, P1-A16).
func (e *env) readCharacters() {
	for _, row := range e.src.ActiveRows(realmNodesTable) {
		if n, ok := intOf(row["node_id"]); ok && (e.node == 0 || build.Node(n) < e.node) {
			e.node = build.Node(n)
		}
	}
	e.manuals = map[build.ClassID]build.ManualID{}
	for _, row := range e.src.ActiveRows(classesTable) {
		id, _ := row["class_id"].(string)
		if list, ok := row["manual_ids"].([]any); ok && len(list) > 0 {
			first, _ := list[0].(string)
			e.manuals[build.ClassID(id)] = build.ManualID(first)
		}
	}
}

// book builds a cast book, with behavior_id overrides on top of the
// configuration.
func (e *env) book(over map[string]string, effects []map[string]any) (*cast.Book, error) {
	var src bind.Source = e.src
	if len(over) > 0 || len(effects) > 0 {
		src = overlay{Source: e.src, behaviors: over, effects: effects}
	}
	return cast.NewBook(src, e.bundle, e.kit)
}

// tickMillis is one loop tick (world_runtime.tick_hz).
func (e *env) tickMillis() num.Millis { return num.Millis(1000 / e.rt.TickHz) }

func intOf(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		return n, err == nil
	}
	return 0, false
}

// overlay sets behavior_id on skills rows (Options.Behaviors) and adds
// effects rows (Options.Effects).
type overlay struct {
	bind.Source
	behaviors map[string]string
	effects   []map[string]any
}

func (o overlay) ActiveRows(table string) []map[string]any {
	rows := o.Source.ActiveRows(table)
	if table == "skill/effects" && len(o.effects) > 0 {
		return append(slices.Clone(rows), o.effects...)
	}
	if table != "skill/skills" {
		return rows
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		id, _ := r["id"].(string)
		if b, ok := o.behaviors[id]; ok {
			r = maps.Clone(r)
			r["behavior_id"] = b
		}
		out = append(out, r)
	}
	return out
}

// seeded hands out the platform streams with the run's seed folded into
// the event ID (TR-21); seed 0 is exactly the live loop's streams.
type seeded struct{ seed uint64 }

func (s *seeded) Combat(ev, seq uint64, tag string) rng.Stream {
	return rng.NewCombat(ev^s.seed, seq, tag)
}
func (s *seeded) Loot(ev, seq uint64) rng.Stream { return rng.NewLoot(ev^s.seed, seq) }
func (s *seeded) Gen(ev, seq uint64) rng.Stream  { return rng.NewGen(ev^s.seed, seq) }
