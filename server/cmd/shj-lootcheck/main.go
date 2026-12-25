// Command shj-lootcheck is the loot sampling check of P2-D10 (07_qa/02 §6;
// 02_requirements/10 §13.2; 07 §16.1; 05 §3.3; test-range TR-28):
//
//	shj-lootcheck offline [-config data/config] [-seed 1] [-deaths 1000000] [-tail-cap 20000000] [-workers n] [-out file]
//	shj-lootcheck db      [-config data/config] [-url postgres://…]... [-since RFC3339] [-all-configs] [-out file]
//
// The database mode reads the committed kill settlements and their loot
// audit; the offline mode drives the game server's settlement planner for
// fixed-seed deaths without a database. Both count by monster, tier,
// grade, slot and aptitude band, compare every cell with the P0 baseline
// and judge it within simultaneous 99% intervals; the report is Markdown.
//
// Exit codes: 0 与基线一致; 1 cannot run (configuration, database);
// 2 usage; 3 与基线不一致 or a data error (two settlements of one death);
// 4 样本不足，无法判定.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

const (
	exitOK           = 0
	exitBlocked      = 1
	exitUsage        = 2
	exitInconsistent = 3
	exitInsufficient = 4
)

// otherConfig is the exclusion reason of a settlement planned under
// another configuration (its baseline differs).
const otherConfig = "配置哈希不同"

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func main() { os.Exit(runMain(os.Args[1:], os.Stdout, os.Stderr)) }

func runMain(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (args[0] != "offline" && args[0] != "db") {
		fmt.Fprintln(stderr, "usage: shj-lootcheck offline|db [flags]")
		return exitUsage
	}
	cmd := args[0]
	fs := flag.NewFlagSet("shj-lootcheck "+cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	configDir := fs.String("config", "data/config", "configuration directory")
	schemaDir := fs.String("schema", "", "schema directory (default: sibling of -config)")
	out := fs.String("out", "", "write the Markdown report to this file instead of stdout")
	seed := fs.Uint64("seed", 1, "offline: random seed")
	deaths := fs.Int64("deaths", DefaultDeaths, "offline: fixed-seed deaths per tier")
	tailCap := fs.Int64("tail-cap", DefaultTailCap, "offline: most deaths per tier when extending for tail cells")
	workers := fs.Int("workers", 0, "offline: parallel planners (0 = GOMAXPROCS)")
	since := fs.String("since", "", "db: only settlements killed at or after this RFC3339 time")
	allConfigs := fs.Bool("all-configs", false, "db: also count settlements planned under another configuration hash")
	var urls multi
	fs.Var(&urls, "url", "db: PostgreSQL URL (repeatable; default $"+persist.EnvDatabaseURL+")")
	if err := fs.Parse(args[1:]); err != nil {
		return exitUsage
	}
	env, err := LoadEnv(*configDir, *schemaDir)
	if err != nil {
		fmt.Fprintf(stderr, "shj-lootcheck: %v\n", err)
		return exitBlocked
	}
	in := ReportInput{Mode: cmd, Env: env, GeneratedAt: clock.System{}.Now().UTC().Format(time.RFC3339)}
	var t *Tally
	if cmd == "offline" {
		var info OfflineInfo
		t, info, err = Offline(env, OfflineInput{Seed: *seed, Deaths: *deaths, TailCap: *tailCap, Workers: *workers})
		in.Offline = &info
	} else {
		t, in.Notes, err = dbTally(env, urls, *since, *allConfigs)
	}
	if err != nil {
		fmt.Fprintf(stderr, "shj-lootcheck %s: %v\n", cmd, err)
		return exitBlocked
	}
	in.Result = Judge(env, t)
	if err := writeOut(in, *out, stdout); err != nil {
		fmt.Fprintf(stderr, "shj-lootcheck: %v\n", err)
		return exitBlocked
	}
	fmt.Fprintf(stderr, "shj-lootcheck %s: %s\n", cmd, in.Result.Verdict)
	return exitOf(in.Result)
}

func exitOf(r Result) int {
	switch r.Verdict {
	case VerdictConsistent:
		return exitOK
	case VerdictInsufficient:
		return exitInsufficient
	}
	return exitInconsistent
}

func writeOut(in ReportInput, path string, stdout io.Writer) error {
	if path == "" {
		WriteReport(stdout, in)
		return nil
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	WriteReport(f, in)
	return f.Close()
}

// dbTally reads every database into one tally (death event IDs are
// unique across servers, so a death settled twice is reported).
func dbTally(env Env, urls []string, since string, allConfigs bool) (*Tally, []string, error) {
	if len(urls) == 0 && os.Getenv(persist.EnvDatabaseURL) != "" {
		urls = []string{os.Getenv(persist.EnvDatabaseURL)}
	}
	if len(urls) == 0 {
		return nil, nil, fmt.Errorf("no database: pass -url or set %s", persist.EnvDatabaseURL)
	}
	var f DBFilter
	if since != "" {
		t, err := time.Parse(time.RFC3339, since)
		if err != nil {
			return nil, nil, fmt.Errorf("-since: %w", err)
		}
		f.Since = t
	}
	ctx := context.Background()
	tally := NewTally(true)
	var notes []string
	for _, u := range urls {
		pool, err := persist.OpenPostgres(ctx, u, "")
		if err != nil {
			return nil, nil, err
		}
		ds, err := ReadDB(ctx, pool, f)
		pool.Close()
		if err != nil {
			return nil, nil, err
		}
		notes = append(notes, fmt.Sprintf("数据库 %s：%d 份结算", persist.Redact(u), len(ds)))
		for _, d := range ds {
			if !allConfigs && d.ConfigHash != env.Rules.ConfigHash {
				tally.Exclude(otherConfig)
				continue
			}
			tally.Add(d)
		}
	}
	return tally, notes, nil
}
