package calc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// maxCachedOverlays bounds the overlay snapshots kept for repeated requests.
const maxCachedOverlays = 16

// SnapshotEnvs serves Envs from data/config: the snapshot loaded at start
// and, per request, overlays built on a private copy of the files. An
// overlay never touches the configuration directory and must pass the same
// loader (schemas and validators) as the base (data/README.md §6).
type SnapshotEnvs struct {
	loader *gamedata.Loader
	dir    string
	binder Binder
	clock  clock.Clock
	base   *Env

	mu    sync.Mutex
	cache map[string]*Env
	order []string
}

// LoadSnapshotEnvs loads dir once. A configuration that fails to load is
// kept as an Env with LoadErr and Issues, so GetConfigStatus can show why.
func LoadSnapshotEnvs(l *gamedata.Loader, dir string, binder Binder, clk clock.Clock) *SnapshotEnvs {
	se := &SnapshotEnvs{loader: l, dir: dir, binder: binder, clock: clk, cache: map[string]*Env{}}
	se.base = se.load(dir)
	return se
}

func (se *SnapshotEnvs) load(dir string) *Env {
	env := &Env{LoadedAt: se.clock.Now(), Domains: schemaDomains(se.loader.Schemas)}
	snap, err := se.loader.Load(dir)
	if err != nil {
		env.LoadErr = err
		var le *gamedata.LoadError
		if errors.As(err, &le) {
			env.Issues = le.Issues
		} else {
			env.Issues = []schema.Issue{{Check: schema.CheckSchema, File: dir, Message: err.Error()}}
		}
		return env
	}
	env.Snapshot, env.Identity, env.Bundle = snap, snap.Identity(), se.binder(snap)
	return env
}

func schemaDomains(reg *schema.Registry) []string {
	if reg == nil {
		return nil
	}
	seen := map[string]bool{}
	for _, t := range reg.TableNames() {
		seen[domainOf(t)] = true
	}
	return sortedKeys(seen)
}

// Base returns the snapshot loaded at start.
func (se *SnapshotEnvs) Base() (*Env, error) { return se.base, nil }

// Overlay returns the Env of the base snapshot with ovs applied.
func (se *SnapshotEnvs) Overlay(ovs []Override) (*Env, error) {
	if se.base.LoadErr != nil {
		return nil, internalErr("configuration failed validation; overrides unavailable")
	}
	key, err := overlayKey(ovs)
	if err != nil {
		return nil, err
	}
	se.mu.Lock()
	cached, ok := se.cache[key]
	se.mu.Unlock()
	if ok {
		return cached, nil
	}
	env, err := se.build(ovs)
	if err != nil {
		return nil, err
	}
	se.mu.Lock()
	defer se.mu.Unlock()
	if _, ok := se.cache[key]; !ok {
		se.cache[key] = env
		se.order = append(se.order, key)
		if len(se.order) > maxCachedOverlays {
			delete(se.cache, se.order[0])
			se.order = se.order[1:]
		}
	}
	return env, nil
}

func overlayKey(ovs []Override) (string, error) {
	keys := make([]string, 0, len(ovs))
	seen := map[string]bool{}
	for _, o := range ovs {
		if o.Key == "" {
			return "", invalid("override key is empty", "ctx.overrides")
		}
		if seen[o.Key] {
			return "", invalid("override key given twice: "+o.Key, "ctx.overrides")
		}
		seen[o.Key] = true
		keys = append(keys, o.Key+"\x00"+o.Value)
	}
	sort.Strings(keys)
	return strings.Join(keys, "\x01"), nil
}

func (se *SnapshotEnvs) build(ovs []Override) (*Env, error) {
	tmp, err := os.MkdirTemp("", "shj-overlay-")
	if err != nil {
		return nil, internalErr("overlay workspace: " + err.Error())
	}
	defer os.RemoveAll(tmp)
	if err := copyConfig(se.dir, tmp); err != nil {
		return nil, internalErr("overlay copy: " + err.Error())
	}
	for _, o := range ovs {
		if err := applyOverride(tmp, se.base.Snapshot, o); err != nil {
			return nil, err
		}
	}
	env := se.load(tmp)
	if env.LoadErr != nil {
		return nil, invalid("覆盖后的配置未通过校验："+env.LoadErr.Error(), "ctx.overrides")
	}
	env.Identity = se.base.Identity
	env.LoadedAt = se.base.LoadedAt
	return env, nil
}

// copyConfig copies the YAML files of the configuration tree.
func copyConfig(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != from && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(to, rel), 0o700)
		}
		if !strings.HasSuffix(d.Name(), ".yaml") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), b, 0o600)
	})
}

func applyOverride(dir string, snap *gamedata.Snapshot, o Override) error {
	val, err := yamlx.Parse([]byte(o.Value))
	if err != nil || val == nil {
		return invalid(fmt.Sprintf("override %s: value is not a JSON literal", o.Key), "ctx.overrides")
	}
	switch {
	case strings.HasPrefix(o.Key, "param:"):
		return applyParam(dir, snap, o.Key, val)
	case strings.HasPrefix(o.Key, "row:"):
		return applyRow(dir, snap, o.Key, val)
	}
	return invalid("override key must be param:<set>/<key> or row:<domain>/<table>/<id>/<field>: "+o.Key, "ctx.overrides")
}

func applyParam(dir string, snap *gamedata.Snapshot, key string, val any) error {
	setID, param, ok := strings.Cut(strings.TrimPrefix(key, "param:"), "/")
	if !ok {
		return invalid("malformed parameter reference "+key, "ctx.overrides")
	}
	ps, ok := snap.ParamSet(setID)
	if !ok || ps.Status == "deprecated" {
		return invalid("parameter set not loaded or deprecated: "+setID, "ctx.overrides")
	}
	old, ok := ps.Params[param]
	if !ok {
		return invalid(fmt.Sprintf("parameter %s not in %s", param, setID), "ctx.overrides")
	}
	if !sameShape(old.Value, val) {
		return invalid(fmt.Sprintf("override %s: value shape differs from the parameter", key), "ctx.overrides")
	}
	return editYAML(filepath.Join(dir, filepath.FromSlash(ps.File)), func(doc any) error {
		params, _ := doc.(map[string]any)["params"].(map[string]any)
		entry, _ := params[param].(map[string]any)
		if entry == nil {
			return invalid("parameter entry missing in "+ps.File, "ctx.overrides")
		}
		entry["value"] = val
		return nil
	})
}

func applyRow(dir string, snap *gamedata.Snapshot, key string, val any) error {
	parts := strings.SplitN(strings.TrimPrefix(key, "row:"), "/", 4)
	if len(parts) != 4 || parts[3] == "" {
		return invalid("malformed row reference "+key, "ctx.overrides")
	}
	table, rowID, path := parts[0]+"/"+parts[1], parts[2], strings.Split(parts[3], ".")
	files := snap.TableFiles(table)
	if len(files) == 0 {
		return invalid("table not loaded: "+table, "ctx.overrides")
	}
	found := false
	for _, f := range files {
		err := editYAML(filepath.Join(dir, filepath.FromSlash(f)), func(doc any) error {
			m, _ := doc.(map[string]any)
			rows, _ := m["rows"].([]any)
			for _, r := range rows {
				row, _ := r.(map[string]any)
				if row == nil || row["id"] != rowID {
					continue
				}
				found = true
				return setPath(row, m["defaults"], path, val, key)
			}
			return errNoChange
		})
		if err != nil && !errors.Is(err, errNoChange) {
			return err
		}
		if found {
			return nil
		}
	}
	return invalid(fmt.Sprintf("row %s not in %s", rowID, table), "ctx.overrides")
}

var errNoChange = errors.New("no change")

// setPath sets row.<path> to val after checking the field exists (in the row
// or its file's defaults) and keeps its shape.
func setPath(row map[string]any, defaults any, path []string, val any, key string) error {
	cur := row
	for i, seg := range path {
		old, ok := cur[seg]
		if !ok && i == 0 {
			if d, _ := defaults.(map[string]any); d != nil {
				old, ok = d[seg]
			}
		}
		if !ok {
			return invalid("field not found: "+key, "ctx.overrides")
		}
		if i == len(path)-1 {
			if !sameShape(old, val) {
				return invalid(fmt.Sprintf("override %s: value shape differs from the field", key), "ctx.overrides")
			}
			cur[seg] = val
			return nil
		}
		next, _ := old.(map[string]any)
		if next == nil {
			return invalid("field path does not lead to a mapping: "+key, "ctx.overrides")
		}
		cur = next
	}
	return nil
}

// sameShape: same scalar kind (integers and decimals count as numbers),
// lists of the same element shape, mappings with the same keys.
func sameShape(old, val any) bool {
	switch o := old.(type) {
	case int64, yamlx.Decimal:
		switch val.(type) {
		case int64, yamlx.Decimal:
			return true
		}
		return false
	case string:
		_, ok := val.(string)
		return ok
	case bool:
		_, ok := val.(bool)
		return ok
	case nil:
		return true
	case []any:
		v, ok := val.([]any)
		if !ok {
			return false
		}
		for _, e := range v {
			if len(o) > 0 && !sameShape(o[0], e) {
				return false
			}
		}
		return true
	case map[string]any:
		v, ok := val.(map[string]any)
		if !ok || len(v) != len(o) {
			return false
		}
		for k, e := range o {
			ve, ok := v[k]
			if !ok || !sameShape(e, ve) {
				return false
			}
		}
		return true
	}
	return false
}

// editYAML parses a configuration file, lets fn change the tree and writes
// it back as JSON (a YAML subset the loader accepts; data/README.md §7 hashes
// the parsed value, not the text).
func editYAML(path string, fn func(doc any) error) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return internalErr("overlay read: " + err.Error())
	}
	doc, err := yamlx.Parse(src)
	if err != nil {
		return internalErr("overlay parse: " + err.Error())
	}
	if err := fn(doc); err != nil {
		return err
	}
	var b strings.Builder
	writeJSON(&b, doc)
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		return internalErr("overlay write: " + err.Error())
	}
	return nil
}
