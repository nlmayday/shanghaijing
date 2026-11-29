// Package check is the CFG-CHK validator registry (P0-D06, P0-D07;
// 06_data/04§16). Every numbered check of the catalog has one entry with its
// failure level, the configuration domains it applies to and its status:
// active, waiting for data in its domains, or not enabled (with the reason).
// shj-cfg check prints the registry as a report; gamedata.Loader runs the
// same registry before a snapshot takes effect (Validator).
//
// Checks never re-implement formulas: anything that needs a calculation calls
// server/internal/rules.
package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

// Level is the failure level of 06_data/04§16.
type Level string

// Failure levels.
const (
	LevelBlocking   Level = "阻塞"
	LevelHigh       Level = "高"
	LevelMedium     Level = "中"
	LevelHighMedium Level = "高/中"
)

// Status is the state of a check in the registry.
type Status string

// Statuses.
const (
	StatusActive       Status = "生效"
	StatusNoData       Status = "该域尚无数据"
	StatusDisabled     Status = "未启用"
	StatusUnregistered Status = "未登记"
)

// Finding is one failure. Blocking findings reject the load and make
// shj-cfg check exit non-zero; the others are warnings.
type Finding struct {
	Check    string `json:"check"`
	File     string `json:"file,omitempty"`
	Row      string `json:"row,omitempty"`
	Path     string `json:"path,omitempty"`
	Message  string `json:"message"`
	Blocking bool   `json:"blocking"`
}

func (f Finding) String() string {
	loc := f.File
	if f.Row != "" {
		loc += " [" + f.Row + "]"
	}
	if f.Path != "" {
		loc += " " + f.Path
	}
	return fmt.Sprintf("%s: %s: %s", f.Check, strings.TrimSpace(loc), f.Message)
}

// Check is one registered validator.
type Check struct {
	ID    string
	Title string
	Level Level
	// Domains are the data/config domains the check reads; nil means all.
	// When none of them holds data the check reports StatusNoData.
	Domains []string
	// Run returns the findings; Blocking defaults from Level when the check
	// leaves it to Finding.Blocking == false and calls ctx.fail.
	Run func(*Context) []Finding
	// Disabled, when set, is why the check is not enabled yet.
	Disabled string
	// Requires, when it returns a reason, disables the check for this run
	// (a rules binding it needs is missing).
	Requires func(*Context) string
	// Pending lists sub-checks that are not enabled yet, with the reason.
	Pending []string
	// Extra marks the checks outside the numbered catalog (P0-D06).
	Extra bool
	// Scoped lists what lies outside the stage scope and has no data yet
	// (P1-D06); called only when a stage scope list is loaded.
	Scoped func(*Context) []string
	// NoDataFinding picks the findings that are not failures but "尚无数据"
	// notes once a stage scope list is loaded.
	NoDataFinding func(Finding) bool
}

// Registry holds the checks in report order.
type Registry struct {
	checks []Check
}

// New returns a registry with the given checks.
func New(checks ...Check) *Registry {
	r := &Registry{}
	for _, c := range checks {
		r.Register(c)
	}
	return r
}

// Register adds or replaces a check.
func (r *Registry) Register(c Check) {
	if i := slices.IndexFunc(r.checks, func(x Check) bool { return x.ID == c.ID }); i >= 0 {
		r.checks[i] = c
		return
	}
	r.checks = append(r.checks, c)
}

// Get returns a registered check.
func (r *Registry) Get(id string) (Check, bool) {
	i := slices.IndexFunc(r.checks, func(x Check) bool { return x.ID == id })
	if i < 0 {
		return Check{}, false
	}
	return r.checks[i], true
}

// Result is one line of the report.
type Result struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Level   Level    `json:"level"`
	Status  Status   `json:"status"`
	Reason  string   `json:"reason,omitempty"`
	Pending []string `json:"pending,omitempty"`
	// NoData lists what lies outside the stage scope: reported as 尚无数据,
	// never as passed (P1-D06).
	NoData   []string  `json:"no_data,omitempty"`
	Extra    bool      `json:"extra,omitempty"`
	Findings []Finding `json:"findings"`
}

// Failed reports whether the line has a blocking finding.
func (r Result) Failed() bool {
	return slices.ContainsFunc(r.Findings, func(f Finding) bool { return f.Blocking })
}

// Report is the result of running the registry on a snapshot.
type Report struct {
	Identity gamedata.Identity `json:"identity"`
	Release  bool              `json:"release"`
	Drafts   int               `json:"draft_count"`
	// Schema lists file-level problems (parse errors, JSON Schema) that
	// belong to no CFG-CHK line.
	Schema  []Finding `json:"schema"`
	Results []Result  `json:"results"`
}

// Blocking reports whether anything blocks the snapshot.
func (rep Report) Blocking() bool {
	if len(rep.Schema) > 0 {
		return true
	}
	return slices.ContainsFunc(rep.Results, Result.Failed)
}

// Run runs every check on ctx.Snap. buildIssues are the problems
// gamedata.Loader.Build found; those with a CFG-CHK id join that line, the
// rest go to Report.Schema. Every catalog id gets one line, in catalog order,
// then the extra checks.
func (r *Registry) Run(ctx *Context, buildIssues []schema.Issue) Report {
	rep := Report{Identity: ctx.Snap.Identity(), Release: ctx.Release, Drafts: ctx.Snap.DraftCount()}
	byCheck := map[string][]Finding{}
	for _, is := range buildIssues {
		f := Finding{Check: is.Check, File: is.File, Row: is.Row, Path: is.Path, Message: is.Message, Blocking: true}
		if strings.HasPrefix(is.Check, "CFG-CHK-") {
			byCheck[is.Check] = append(byCheck[is.Check], f)
			continue
		}
		rep.Schema = append(rep.Schema, f)
	}
	for _, e := range Catalog {
		c, ok := r.Get(e.ID)
		if !ok {
			rep.Results = append(rep.Results, Result{ID: e.ID, Title: e.Title, Level: e.Level, Status: StatusUnregistered, Findings: byCheck[e.ID]})
			continue
		}
		rep.Results = append(rep.Results, r.runOne(ctx, c, byCheck[e.ID]))
	}
	for _, c := range r.checks {
		if c.Extra {
			rep.Results = append(rep.Results, r.runOne(ctx, c, nil))
		}
	}
	return rep
}

func (r *Registry) runOne(ctx *Context, c Check, pre []Finding) Result {
	res := Result{ID: c.ID, Title: c.Title, Level: c.Level, Pending: c.Pending, Extra: c.Extra, Findings: pre}
	switch {
	case c.Disabled != "":
		res.Status, res.Reason = StatusDisabled, c.Disabled
	case !ctx.hasData(c.Domains):
		res.Status = StatusNoData
	case c.Requires != nil && c.Requires(ctx) != "":
		res.Status, res.Reason = StatusDisabled, c.Requires(ctx)
	default:
		res.Status = StatusActive
		if c.Run != nil {
			res.Findings = append(res.Findings, c.Run(ctx)...)
		}
	}
	if res.Status == StatusActive && ctx.Scope != nil {
		res.NoData = scopeNotes(ctx, c, &res)
	}
	res.Findings = dedupe(res.Findings)
	if res.Findings == nil {
		res.Findings = []Finding{}
	}
	return res
}

// scopeNotes collects the 尚无数据 lines of a check under a stage scope list,
// moving the findings the check marks as such out of res.Findings.
func scopeNotes(ctx *Context, c Check, res *Result) []string {
	var notes []string
	if c.Scoped != nil {
		notes = append(notes, c.Scoped(ctx)...)
	}
	if c.NoDataFinding != nil {
		kept := res.Findings[:0:0]
		for _, f := range res.Findings {
			if !f.Blocking && c.NoDataFinding(f) {
				notes = append(notes, f.String())
				continue
			}
			kept = append(kept, f)
		}
		res.Findings = kept
	}
	return notes
}

func dedupe(fs []Finding) []Finding {
	seen := map[string]bool{}
	var out []Finding
	for _, f := range fs {
		k := f.String()
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, f)
	}
	return out
}

// Validator returns the gamedata.Loader hook: it runs the registry with the
// context template (mode, targets) on the candidate snapshot and returns the
// blocking findings as load issues.
func (r *Registry) Validator(tmpl Context) gamedata.Validator {
	return func(s *gamedata.Snapshot) []schema.Issue {
		ctx := tmpl
		ctx.Snap = s
		var out []schema.Issue
		for _, res := range r.Run(&ctx, nil).Results {
			for _, f := range res.Findings {
				if f.Blocking {
					out = append(out, schema.Issue{Check: f.Check, File: f.File, Row: f.Row, Path: f.Path, Message: f.Message})
				}
			}
		}
		return out
	}
}
