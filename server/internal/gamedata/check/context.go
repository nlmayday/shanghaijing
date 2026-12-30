package check

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// Files under data/schema/_common the checks read.
const (
	TargetsFile       = "_common/check_targets.yaml"
	StateMachinesFile = "_common/state_machines.yaml"
)

// Targets are the counts and code sets the catalog fixes
// (data/schema/_common/check_targets.yaml); checks read them from there, not
// from code.
type Targets struct {
	Counts                 map[string]int64 `json:"counts"`
	Qualities              []string         `json:"qualities"`
	TopQualities           []string         `json:"top_qualities"`
	BoundSoulCategories    []string         `json:"bound_soul_categories"`
	TeamBossRanks          []string         `json:"team_boss_ranks"`
	QualityPoolSourceTypes []string         `json:"quality_pool_source_types"`
	ValuationAssetTypes    []string         `json:"valuation_asset_types"`
	Accounts               struct {
		Offline string `json:"offline"`
		Catchup string `json:"catchup"`
		Pass    string `json:"pass"`
	} `json:"accounts"`
	QuestTypes struct {
		Main string `json:"main"`
		Side string `json:"side"`
	} `json:"quest_types"`
	// UnlockIDs is the closed vocabulary of non-skill realm_nodes.unlock_ids (P2-S02).
	UnlockIDs        []string `json:"unlock_ids"`
	QuestSubBudgets  []string `json:"quest_sub_budgets"`
	QuestBudgetIDs   []string `json:"quest_budget_ids"`
	PassCultivation  []string `json:"pass_cultivation_fields"`
	ForbiddenPaid    []string `json:"forbidden_paid_fields"`
	CompComponents   []string `json:"comp_components"`
	CriticalTextKeys []string `json:"critical_text_key_fields"`
	MinSpeedWindows  int64    `json:"min_speed_windows"`
	// StatusStackLimitPending lists LAYERS statuses whose source text gives no
	// layer limit yet (ISS-113): reported as warnings, not errors.
	StatusStackLimitPending []string `json:"status_stack_limit_pending"`
	// QuestAggroPending lists <quest>/<objective>/<spawn group> pairs found
	// inside a dangerous aggro reach and waiting for the controller's ruling
	// (ISS-371): reported as warnings, not errors.
	QuestAggroPending []string `json:"quest_aggro_pending"`
	// SourceMaxQuality is the highest equipment quality a shop or quest
	// source may produce (P2-D08, CFG-X-SOURCE-QUALITY).
	SourceMaxQuality string `json:"source_max_quality"`
}

// Count returns a named target count or fails loudly in the finding.
func (t Targets) Count(name string) (int64, bool) {
	v, ok := t.Counts[name]
	return v, ok
}

// Context is what a check sees.
type Context struct {
	Snap    *gamedata.Snapshot
	Schemas *schema.Registry
	Targets Targets
	// StateMachines lists the resolvable state_machine_ref values.
	StateMachines []string
	// Release is publication mode (release.yaml present or shj-cfg --release):
	// CFG-CHK-013 blocks and references into empty tables block.
	Release bool
	// IssuingValidation is set by shj-cfg check, which issues validation_id
	// itself: a missing validation_id is then not a failure.
	IssuingValidation bool
	// Binders bind the snapshot to rules parameters (gamedata/bind, P0-D11).
	Binders Binders
	// Text is the localization and asset catalog CFG-CHK-011 needs; nil
	// disables that check.
	Text *TextCatalog
	// Maps are the map sources under data/maps (P1-S05); nil disables the
	// map checks (the runtime loader does not read map sources).
	Maps *mapsrc.Set
	// Scope is the stage scope list (P1-D06); nil means no scope: count and
	// resource checks run on every object.
	Scope *Scope
	// Events is the telemetry event registration list (P2-D13,
	// CFG-X-EVENT-SOURCE); nil disables that check.
	Events *EventRegistry
}

// LoadSupport reads the targets and state-machine list under schemaDir.
func LoadSupport(schemaDir string) (Targets, []string, error) {
	var t Targets
	if err := readJSONish(filepath.Join(schemaDir, TargetsFile), &t); err != nil {
		return Targets{}, nil, err
	}
	var sm struct {
		StateMachines []string `json:"state_machines"`
	}
	if err := readJSONish(filepath.Join(schemaDir, StateMachinesFile), &sm); err != nil {
		return Targets{}, nil, err
	}
	return t, sm.StateMachines, nil
}

func readJSONish(path string, into any) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("check support file: %w", err)
	}
	doc, err := yamlx.Parse(src)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	b, err := json.Marshal(plain(doc))
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := json.Unmarshal(b, into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func plain(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = plain(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = plain(e)
		}
		return out
	case yamlx.Decimal:
		return json.Number(string(x))
	}
	return v
}

// hasData reports whether any of the domains holds a table or a parameter
// set; nil domains always apply.
func (c *Context) hasData(domains []string) bool {
	if domains == nil {
		return true
	}
	for _, t := range c.Snap.Tables() {
		if slices.Contains(domains, domainOf(t)) {
			return true
		}
	}
	for _, id := range c.Snap.ParamSetIDs() {
		ps, _ := c.Snap.ParamSet(id)
		if slices.Contains(domains, domainOf(ps.File)) {
			return true
		}
	}
	return false
}

func domainOf(name string) string {
	d, _, _ := strings.Cut(name, "/")
	return d
}

// rows returns the rows of a table that are not deprecated or disabled
// (drafts count: they take part in checks, data/README.md §4).
func (c *Context) rows(table string) []gamedata.Row {
	var out []gamedata.Row
	for _, r := range c.Snap.TableRows(table) {
		if s := r.Data["status"]; s == "deprecated" || s == "disabled" {
			continue
		}
		out = append(out, r)
	}
	return out
}

// loaded reports whether a table has at least one file in the snapshot.
func (c *Context) loaded(table string) bool {
	return len(c.Snap.TableFiles(table)) > 0
}

// fail builds a finding; it blocks when the check's catalog level is 阻塞.
func fail(id string, r gamedata.Row, path, format string, args ...any) Finding {
	return Finding{Check: id, File: r.File, Row: rowID(r), Path: path, Message: fmt.Sprintf(format, args...), Blocking: blocking(id)}
}

// failTable builds a finding about a whole table.
func failTable(id, table, format string, args ...any) Finding {
	return Finding{Check: id, File: table, Message: fmt.Sprintf(format, args...), Blocking: blocking(id)}
}

func blocking(id string) bool {
	for _, e := range Catalog {
		if e.ID == id {
			return e.Level == LevelBlocking
		}
	}
	return true // extra checks block at publication (P0-D06)
}

func rowID(r gamedata.Row) string {
	s, _ := r.Data["id"].(string)
	return s
}

// str, num, list, obj read row fields defensively: checks run on snapshots
// whose rows may have failed their schema.
func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func intv(m map[string]any, k string) (int64, bool) {
	v, ok := m[k].(int64)
	return v, ok
}

func list(m map[string]any, k string) []any {
	l, _ := m[k].([]any)
	return l
}

func obj(m map[string]any, k string) map[string]any {
	o, _ := m[k].(map[string]any)
	return o
}

func strs(v []any) []string {
	out := make([]string, 0, len(v))
	for _, e := range v {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// countTarget checks a row count against a named target.
func (c *Context) countTarget(id, table, name string, got int) []Finding {
	want, ok := c.Targets.Count(name)
	if !ok {
		return []Finding{failTable(id, TargetsFile, "target count %q missing", name)}
	}
	if int64(got) != want {
		return []Finding{failTable(id, table, "%s: %d, want %d (%s)", name, got, want, TargetsFile)}
	}
	return nil
}
