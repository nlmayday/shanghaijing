// Command shj-reconcile is the asset reconciliation report of P2-D12
// (07_qa/02 §5, §5.1 BASE-B01, §13; 05_technology/02 §3, §4;
// FR-ASSET-001–003; NFR-OBS-002, NFR-OBS-003):
//
//	shj-reconcile [-config data/config] [-url postgres://…] [-since 24h|RFC3339] [-until RFC3339]
//	              [-out file] [-alert-log file] [-samples 50] [-timeout 5m]
//
// It reads the committed asset state in one READ ONLY transaction — it
// never writes — and checks instance place uniqueness, the wallet ledgers,
// generation root events, stack ledgers, the expiry of ground drops and
// buyback entries and the soul red line; it sums the window's item output by source and the
// window's currency flows by business type. The report is Markdown.
//
// Exit codes: 0 无差异; 1 cannot run (configuration, database); 2 usage;
// 3 有差异. With -alert-log, a discrepancy or a failed run appends one JSON
// alert line there (and always to stderr).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

const defaultSamples = 50

func main() { os.Exit(runMain(os.Args[1:], clock.System{}, os.Stdout, os.Stderr)) }

type options struct {
	configDir, schemaDir, url, since, until, out, alertLog string
	samples                                                int
	timeout                                                time.Duration
}

func parseFlags(args []string, stderr io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("shj-reconcile", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.configDir, "config", "data/config", "configuration directory")
	fs.StringVar(&o.schemaDir, "schema", "", "schema directory (default: sibling of -config)")
	fs.StringVar(&o.url, "url", "", "PostgreSQL URL (default $"+persist.EnvDatabaseURL+")")
	fs.StringVar(&o.since, "since", "", "flow window start: RFC3339, or a duration before -until (24h); default the ledger's start")
	fs.StringVar(&o.until, "until", "", "flow window end and the state's as-of time, RFC3339; default now")
	fs.StringVar(&o.out, "out", "", "write the Markdown report to this file instead of stdout")
	fs.StringVar(&o.alertLog, "alert-log", "", "append a JSON alert line here on a discrepancy or a failed run")
	fs.IntVar(&o.samples, "samples", defaultSamples, "findings listed per category (0 = all)")
	fs.DurationVar(&o.timeout, "timeout", 5*time.Minute, "upper bound of the database read")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected arguments %q", fs.Args())
	}
	if o.url == "" {
		o.url = os.Getenv(persist.EnvDatabaseURL)
	}
	return o, nil
}

// parseWindow resolves -since and -until against now.
func parseWindow(since, until string, now time.Time) (Window, error) {
	w := Window{Until: now.UTC()}
	if until != "" {
		t, err := time.Parse(time.RFC3339, until)
		if err != nil {
			return w, fmt.Errorf("-until: %w", err)
		}
		w.Until = t.UTC()
	}
	switch {
	case since == "":
	case strings.ContainsAny(since, "T:"):
		t, err := time.Parse(time.RFC3339, since)
		if err != nil {
			return w, fmt.Errorf("-since: %w", err)
		}
		w.Since = t.UTC()
	default:
		d, err := time.ParseDuration(since)
		if err != nil || d <= 0 {
			return w, fmt.Errorf("-since %q: want RFC3339 or a positive duration", since)
		}
		w.Since = w.Until.Add(-d)
	}
	if !w.Since.IsZero() && !w.Since.Before(w.Until) {
		return w, errors.New("-since must be before -until")
	}
	return w, nil
}

func runMain(args []string, clk clock.Clock, stdout, stderr io.Writer) int {
	o, err := parseFlags(args, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "shj-reconcile: %v\n", err)
		return exitUsage
	}
	w, err := parseWindow(o.since, o.until, clk.Now())
	if err != nil {
		fmt.Fprintf(stderr, "shj-reconcile: %v\n", err)
		return exitUsage
	}
	h := Header{Build: buildinfo.Get(), Window: w, AsOf: w.Until, Database: persist.Redact(o.url)}
	r, err := run(o, h)
	if err != nil {
		fmt.Fprintf(stderr, "shj-reconcile: %v\n", err)
		a := newAlert(clk.Now(), alertFailed, r.Header, o.out)
		a.Error = err.Error()
		if aerr := emitAlert(stderr, o.alertLog, a); aerr != nil {
			fmt.Fprintf(stderr, "shj-reconcile: %v\n", aerr)
		}
		return exitBlocked
	}
	r.Header.GeneratedAt = clk.Now().UTC()
	if err := writeOut(r, o.out, stdout); err != nil {
		fmt.Fprintf(stderr, "shj-reconcile: %v\n", err)
		return exitBlocked
	}
	code := exitFor(r.Findings)
	if code != exitOK {
		if err := emitAlert(stderr, o.alertLog, discrepancyAlert(clk.Now(), r, o.out)); err != nil {
			fmt.Fprintf(stderr, "shj-reconcile: %v\n", err)
		}
	}
	fmt.Fprintf(stderr, "shj-reconcile: %d 条差异，报告 %s\n", len(r.Findings), orStdout(o.out))
	return code
}

// run loads the configuration, reads the database and checks it.
func run(o options, h Header) (Report, error) {
	r := Report{Header: h, SampleLimit: o.samples}
	snap, err := loadConfig(o.configDir, o.schemaDir)
	if err != nil {
		return r, err
	}
	r.Header.ConfigVersion, r.Header.ConfigHash = snap.Version(), snap.Hash()
	if r.Header.Grace, err = graceFrom(snap); err != nil {
		return r, err
	}
	if o.url == "" {
		return r, fmt.Errorf("no database: pass -url or set %s", persist.EnvDatabaseURL)
	}
	ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
	defer cancel()
	pool, err := persist.OpenPostgres(ctx, o.url, "")
	if err != nil {
		return r, err
	}
	defer pool.Close()
	st, fl, info, err := Read(ctx, pool, ReadInput{Window: h.Window, AsOf: h.AsOf, Grace: r.Header.Grace})
	if err != nil {
		return r, err
	}
	r.Header.ReadOnly, r.Header.DBHashes, r.Header.SoulsChecked = info.ReadOnly, fl.ConfigHashes, info.SoulsChecked
	st.SoulsChecked, st.DropOnlyQualities = info.SoulsChecked, dropOnlyQualities(snap)
	inv, err := inventory.BindRules(snap)
	if err != nil {
		return r, fmt.Errorf("config: %w", err)
	}
	st.FreeCapacity = inv.Capacity
	r.Header.Scope = ScopeOf(st)
	r.Sources = SummarizeSources(fl.Items)
	r.Currency = SummarizeCurrency(fl.Wallet)
	r.Findings = append(Check(st), SourceFindings(r.Sources, r.Currency)...)
	return r, nil
}

// Configuration of the reconciliation (ISS-396③): its own parameter set.
const (
	reconcileSet      = "RECONCILE-V1"
	reconcileGraceKey = "reconcile.expiry_grace_ms"
	qualitiesTable    = "item/qualities"
	dropOnlyRule      = "DROP_ONLY"
)

// graceFrom reads the expiry grace, RECONCILE-V1 reconcile.expiry_grace_ms;
// a missing key stops the run (no default in code).
func graceFrom(snap *gamedata.Snapshot) (time.Duration, error) {
	ms, err := (bind.Resolver{Src: snap}).Millis("param:" + reconcileSet + "/" + reconcileGraceKey)
	if err != nil {
		return 0, fmt.Errorf("config: %s %s: %w", reconcileSet, reconcileGraceKey, err)
	}
	if ms <= 0 {
		return 0, fmt.Errorf("config: %s %s must be positive, got %d", reconcileSet, reconcileGraceKey, ms)
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// dropOnlyQualities are the qualities whose natural source rule is DROP_ONLY
// (item/qualities: xian, shen), the soul red line's qualities.
func dropOnlyQualities(snap *gamedata.Snapshot) map[string]bool {
	out := map[string]bool{}
	for _, row := range snap.ActiveRows(qualitiesTable) {
		if rule, _ := row["natural_source_rule"].(string); rule == dropOnlyRule {
			if id, _ := row["quality_id"].(string); id != "" {
				out[id] = true
			}
		}
	}
	return out
}

func loadConfig(configDir, schemaDir string) (*gamedata.Snapshot, error) {
	if schemaDir == "" {
		schemaDir = filepath.Join(filepath.Dir(configDir), "schema")
	}
	reg, err := schema.Load(schemaDir)
	if err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.System{}}).Load(configDir)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return snap, nil
}

func orStdout(path string) string {
	if path == "" {
		return "标准输出"
	}
	return path
}

func writeOut(r Report, path string, stdout io.Writer) error {
	if path == "" {
		WriteReport(stdout, r)
		return nil
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("report: %w", err)
	}
	WriteReport(f, r)
	if err := f.Close(); err != nil {
		return fmt.Errorf("report: %w", err)
	}
	return nil
}
