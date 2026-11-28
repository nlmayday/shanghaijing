package gamedata

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

const (
	releaseFile = "release.yaml"
	paramsDir   = "params"
)

// Validator is a whole-snapshot check (the CFG-CHK registry of P0-D06 plugs
// in here). Any issue it returns rejects the load.
type Validator func(*Snapshot) []schema.Issue

// Loader turns a data/config directory into a snapshot.
type Loader struct {
	Schemas    *schema.Registry
	Validators []Validator
	Clock      clock.Clock
}

// LoadError lists every problem that rejected a load.
type LoadError struct {
	Issues []schema.Issue
}

func (e *LoadError) Error() string {
	lines := make([]string, len(e.Issues))
	for i, is := range e.Issues {
		lines[i] = is.String()
	}
	return fmt.Sprintf("config rejected (%d issue(s)):\n%s", len(e.Issues), strings.Join(lines, "\n"))
}

type parsedFile struct {
	rel string // config-relative, slash-separated
	doc any
}

// Load parses, validates and snapshots every file under dir. Nothing is
// returned unless the whole directory is valid and every validator passes
// (06_data/04§14).
func (l *Loader) Load(dir string) (*Snapshot, error) {
	snap, issues, err := l.Build(dir)
	if err != nil {
		return nil, err
	}
	if len(issues) > 0 {
		return nil, &LoadError{Issues: issues}
	}
	for _, v := range l.Validators {
		issues = append(issues, v(snap)...)
	}
	if len(issues) > 0 {
		return nil, &LoadError{Issues: issues}
	}
	return snap, nil
}

// Build parses and checks every file under dir against its schema and
// returns the snapshot together with every problem found; validators are not
// run. The snapshot holds every row that parsed, valid or not, so reports
// (shj-cfg check) can run all checks on it. Only an unreadable directory is
// an error; such a snapshot must never be installed when issues is not empty.
func (l *Loader) Build(dir string) (*Snapshot, []schema.Issue, error) {
	files, err := configFiles(dir)
	if err != nil {
		return nil, nil, err
	}
	var issues []schema.Issue
	hashes := map[string]string{}
	tables := map[string][]parsedFile{}
	var params []parsedFile
	var release any
	for _, rel := range files {
		doc, err := readYAML(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			issues = append(issues, schema.Issue{Check: schema.CheckSchema, File: rel, Message: err.Error()})
			continue
		}
		if rel == releaseFile {
			release = doc
			continue
		}
		hashes[rel] = sha256Hex(canonicalJSON(doc))
		if isParamFile(rel) {
			params = append(params, parsedFile{rel, doc})
			continue
		}
		name, ok := l.tableFor(rel)
		if !ok {
			issues = append(issues, schema.Issue{Check: schema.CheckSchema, File: rel, Message: "no schema for table " + strings.TrimSuffix(rel, ".yaml")})
			continue
		}
		tables[name] = append(tables[name], parsedFile{rel, doc})
	}
	snap := &Snapshot{tables: map[string]*tableData{}, paramSets: map[string]ParamSet{}}
	issues = append(issues, l.buildTables(snap, tables, hashes)...)
	issues = append(issues, buildParamSets(l.Schemas, snap, params)...)
	snap.paramUses = l.paramUses(snap)
	id, idIssues := l.identity(release, hashLines(hashes))
	issues = append(issues, idIssues...)
	snap.identity = id
	return snap, issues, nil
}

// tableFor maps a file to its table: <dir>/<stem> when that table exists,
// else the directory itself (a table split into several files).
func (l *Loader) tableFor(rel string) (string, bool) {
	stem := strings.TrimSuffix(rel, ".yaml")
	if _, ok := l.Schemas.Table(stem); ok {
		return stem, true
	}
	if dir := path.Dir(stem); dir != "." {
		if _, ok := l.Schemas.Table(dir); ok {
			return dir, true
		}
	}
	return "", false
}

func (l *Loader) buildTables(snap *Snapshot, tables map[string][]parsedFile, hashes map[string]string) []schema.Issue {
	var issues []schema.Issue
	for _, name := range sortedNames(tables) {
		tb, _ := l.Schemas.Table(name)
		parts := tables[name]
		td := &tableData{}
		fileHashes := map[string]string{}
		for _, p := range parts {
			issues = append(issues, tb.ValidateDoc(p.rel, p.doc)...)
			rows := tb.Rows(p.doc)
			td.rows = append(td.rows, rows...)
			for range rows {
				td.rowFiles = append(td.rowFiles, p.rel)
			}
			td.files = append(td.files, p.rel)
			fileHashes[p.rel] = hashes[p.rel]
		}
		if len(parts) > 1 {
			issues = append(issues, tb.Uniqueness(name, td.rows)...)
			td.hash = hashLines(fileHashes)
		} else {
			td.hash = hashes[parts[0].rel]
		}
		for _, r := range td.rows {
			if r["status"] == "draft" {
				snap.drafts++
			}
		}
		snap.tables[name] = td
	}
	return issues
}

func buildParamSets(reg *schema.Registry, snap *Snapshot, files []parsedFile) []schema.Issue {
	var issues []schema.Issue
	for _, f := range files {
		bad := reg.ValidateDocument(schema.ParamSetDocument, f.rel, f.doc)
		if len(bad) == 0 {
			bad = reg.ValidateParamSet(f.rel, f.doc)
		}
		issues = append(issues, bad...)
		if len(bad) > 0 {
			continue
		}
		m := f.doc.(map[string]any)
		id, _ := m["param_set"].(string)
		meta, _ := m["meta"].(map[string]any)
		issue := func(msg string) {
			issues = append(issues, schema.Issue{Check: "CFG-CHK-001", File: f.rel, Message: msg})
		}
		if stem := strings.TrimSuffix(path.Base(f.rel), ".yaml"); stem != id {
			issue(fmt.Sprintf("param_set %s must match the file name %s", id, stem))
			continue
		}
		if meta["id"] != strings.ToLower(id) {
			issue(fmt.Sprintf("meta.id must be %s", strings.ToLower(id)))
		}
		if prev, dup := snap.paramSets[id]; dup {
			issue(fmt.Sprintf("param_set %s also defined in %s", id, prev.File))
			continue
		}
		ps := ParamSet{ID: id, File: f.rel, Sources: toStrings(m["sources"]), Params: map[string]Param{}}
		ps.Status, _ = meta["status"].(string)
		for k, raw := range m["params"].(map[string]any) {
			p := raw.(map[string]any)
			ps.Params[k] = Param{Type: p["type"].(string), Value: p["value"]}
		}
		snap.paramSets[id] = ps
	}
	return issues
}

// identity reads release.yaml when present (data/README.md §7).
func (l *Loader) identity(release any, hash string) (Identity, []schema.Issue) {
	now := time.Unix(0, 0)
	if l.Clock != nil {
		now = l.Clock.Now()
	}
	id := Identity{
		ConfigVersion: "dev-" + hash[:12],
		ConfigHash:    hash,
		EffectiveAt:   now.UTC().Format(time.RFC3339),
	}
	if release == nil {
		return id, nil
	}
	m, ok := release.(map[string]any)
	if !ok {
		return id, []schema.Issue{{Check: "CFG-CHK-013", File: releaseFile, Message: "release.yaml must be a mapping"}}
	}
	id.Release = true
	id.ConfigVersion, _ = m["config_version"].(string)
	id.EffectiveAt, _ = m["effective_at"].(string)
	id.ChangeID, _ = m["change_id"].(string)
	id.ValidationID, _ = m["validation_id"].(string)
	id.ApprovalIDs = toStrings(m["approval_ids"])
	id.ChangeLevels = toStrings(m["change_levels"])
	return id, nil
}

func configFiles(dir string) ([]string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("config dir: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("config dir %s is not a directory", dir)
	}
	var files []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".yaml") && !strings.HasPrefix(d.Name(), ".") {
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan config dir: %w", err)
	}
	sort.Strings(files)
	return files, nil
}

func isParamFile(rel string) bool {
	parts := strings.Split(rel, "/")
	return len(parts) == 3 && parts[1] == paramsDir
}

func readYAML(p string) (any, error) {
	src, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return yamlx.Parse(src)
}

func toStrings(v any) []string {
	items, _ := v.([]any)
	out := make([]string, 0, len(items))
	for _, it := range items {
		if s, ok := it.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func sortedNames[V any](m map[string]V) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
