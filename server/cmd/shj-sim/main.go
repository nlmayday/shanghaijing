// Command shj-sim runs the numeric simulations and deterministic reports of
// P0-D11–D14:
//
//	shj-sim <command> [-config data/config] [-schema data/schema] [-seed n]
//	                  [-override key=value]... [-json file] [-out file]
//
// It loads and validates the configuration, binds it with gamedata/bind,
// applies -override on a private copy (never on data/config), runs the
// command and prints a Markdown report (or writes it to -out) and,
// with -json, the machine-readable report. Two runs of the same command and
// seed print the same bytes apart from the generated-at line.
//
// Exit codes: 0 report written, 1 the command cannot run (missing data or
// not delivered yet), 2 usage or input error.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi/calc"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

const (
	exitOK      = 0
	exitBlocked = 1
	exitUsage   = 2
)

// commands maps a subcommand to its report function.
var commands = map[string]func(bind.Bundle) (sim.Report, error){
	"cost": sim.Cost,
}

// blocked names the subcommands that cannot run yet and why.
var blocked = map[string]string{
	"arbitrage": "等数据：NPC 回收价参数（vendor.base、vendor.min、vendor.cap）未录入",
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func main() { os.Exit(runMain(os.Args[1:], os.Stdout, os.Stderr)) }

func runMain(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: shj-sim <command> [flags]; commands:", names())
		return exitUsage
	}
	cmd := args[0]
	if _, ok := combatCommands[cmd]; ok {
		return runCombat(cmd, args[1:], stdout, stderr)
	}
	fn, ok := commands[cmd]
	ic, isInput := inputCommands[cmd]
	if why, isBlocked := blocked[cmd]; isBlocked {
		fmt.Fprintf(stderr, "shj-sim %s: %s\n", cmd, why)
		return exitBlocked
	}
	if !ok && !isInput {
		fmt.Fprintf(stderr, "shj-sim: unknown command %q; commands: %s\n", cmd, names())
		return exitUsage
	}
	fs := flag.NewFlagSet("shj-sim "+cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	configDir := fs.String("config", "data/config", "configuration directory")
	schemaDir := fs.String("schema", "", "schema directory (default: sibling of -config)")
	seed := fs.Uint64("seed", 1, "random seed")
	samples := fs.Int64("samples", 0, "sample size of Monte Carlo commands (0 = the command's default)")
	jsonOut := fs.String("json", "", "also write the JSON report to this file")
	mdOut := fs.String("out", "", "write the Markdown report to this file instead of stdout")
	cpuProf := fs.String("cpuprofile", "", "write a CPU profile of the run to this file")
	var overrides multi
	fs.Var(&overrides, "override", "key=value parameter override for this run only (repeatable)")
	if err := fs.Parse(args[1:]); err != nil {
		return exitUsage
	}
	if *schemaDir == "" {
		*schemaDir = filepath.Join(filepath.Dir(*configDir), "schema")
	}
	stop, err := startCPUProfile(*cpuProf, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "shj-sim %s: %v\n", cmd, err)
		return exitUsage
	}
	defer stop()
	env, err := loadEnv(*configDir, *schemaDir, overrides)
	if err != nil {
		fmt.Fprintf(stderr, "shj-sim %s: %v\n", cmd, err)
		return exitUsage
	}
	var rep sim.Report
	if isInput {
		in := simInput{env: env, seed: *seed, samples: *samples, root: repoRoot(*configDir)}
		if len(overrides) > 0 {
			in.base = func() (*calc.Env, error) { return loadEnv(*configDir, *schemaDir, nil) }
		}
		rep, err = ic(in)
	} else {
		rep, err = fn(env.Bundle)
	}
	if err != nil {
		fmt.Fprintf(stderr, "shj-sim %s: %v\n", cmd, err)
		return exitBlocked
	}
	rep.ConfigHash, rep.ConfigVersion, rep.Seed = env.Identity.ConfigHash, env.Identity.ConfigVersion, *seed
	rep.Overrides, rep.GeneratedAt = overrides, clock.System{}.Now().UTC().Format(time.RFC3339)
	return write(rep, *mdOut, *jsonOut, stdout, stderr)
}

func names() string {
	var out []string
	for k := range commands {
		out = append(out, k)
	}
	for k := range inputCommands {
		out = append(out, k)
	}
	for k := range blocked {
		out = append(out, k)
	}
	for k := range combatCommands {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

// loadEnv loads the configuration through the same loader and overlay as
// the workbench; overrides go to a private copy.
func loadEnv(configDir, schemaDir string, overrides []string) (*calc.Env, error) {
	reg, err := schema.Load(schemaDir)
	if err != nil {
		return nil, err
	}
	clk := clock.System{}
	envs := calc.LoadSnapshotEnvs(&gamedata.Loader{Schemas: reg, Clock: clk}, configDir, bind.Bind, clk)
	base, _ := envs.Base()
	if base.LoadErr != nil {
		return nil, base.LoadErr
	}
	if len(overrides) == 0 {
		return base, nil
	}
	ovs := make([]calc.Override, 0, len(overrides))
	for _, o := range overrides {
		k, v, ok := strings.Cut(o, "=")
		if !ok || k == "" {
			return nil, errors.New("override must be key=value: " + o)
		}
		ovs = append(ovs, calc.Override{Key: k, Value: v})
	}
	return envs.Overlay(ovs)
}

func write(rep sim.Report, mdOut, jsonOut string, stdout, stderr io.Writer) int {
	md := rep.Markdown()
	if mdOut != "" {
		if err := os.WriteFile(mdOut, []byte(md), 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return exitUsage
		}
	} else {
		fmt.Fprint(stdout, md)
	}
	if jsonOut != "" {
		b, err := rep.JSON()
		if err == nil {
			err = os.WriteFile(jsonOut, b, 0o644)
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return exitUsage
		}
	}
	return exitOK
}
