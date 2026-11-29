// Command shj-cfg checks, hashes and documents data/config (P0-D06):
//
//	shj-cfg check [-config data/config] [-schema data/schema] [-root .] [-maps dir] [-release] [-json file] [-text catalog]
//	shj-cfg hash  [-config data/config] [-schema data/schema]
//	shj-cfg doc   [-config data/config] [-schema data/schema] [-out file]
//	shj-cfg version
//
// check loads the configuration, runs the CFG-CHK registry (the same one
// gamedata.Loader runs before a snapshot takes effect) and prints one line per
// catalog id; it also validates the test-range documents (*.testcase.yaml,
// *.loadout.yaml under -root and the examples in data/schema/testcase) and
// the map sources under -maps (default <root>/data/maps), whose points and
// areas configuration references are resolved in (P1-S05). A
// passing run prints the validation_id for the release manifest.
//
// Exit codes: 0 pass, 1 a blocking failure, 2 usage or input error.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/checkbind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

type app struct {
	clock clock.Clock
	out   io.Writer
}

func main() {
	os.Exit(app{clock: clock.System{}, out: os.Stdout}.run(os.Args[1:]))
}

func (a app) run(args []string) int {
	if len(args) == 0 {
		a.usage()
		return exitUsage
	}
	cmds := map[string]func([]string) int{
		"check":   a.runCheck,
		"hash":    a.runHash,
		"doc":     a.runDoc,
		"version": func([]string) int { fmt.Fprintln(a.out, buildinfo.Get()); return exitOK },
	}
	cmd, ok := cmds[args[0]]
	if !ok {
		fmt.Fprintf(a.out, "shj-cfg: unknown subcommand %q\n", args[0])
		a.usage()
		return exitUsage
	}
	return cmd(args[1:])
}

func (a app) usage() {
	fmt.Fprintln(a.out, "usage: shj-cfg check|hash|doc|version [flags]")
}

// common holds the flags every subcommand takes.
type common struct {
	config, schema string
}

func (a app) flags(name string, c *common) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(a.out)
	fs.StringVar(&c.config, "config", "data/config", "configuration directory")
	fs.StringVar(&c.schema, "schema", "data/schema", "schema directory")
	return fs
}

// build loads the schemas and builds the snapshot without validators.
func (a app) build(c common) (*schema.Registry, *gamedata.Snapshot, []schema.Issue, error) {
	reg, err := schema.Load(c.schema)
	if err != nil {
		return nil, nil, nil, err
	}
	l := &gamedata.Loader{Schemas: reg, Clock: a.clock}
	snap, issues, err := l.Build(c.config)
	if err != nil {
		return nil, nil, nil, err
	}
	return reg, snap, issues, nil
}

func (a app) runHash(args []string) int {
	var c common
	if err := a.flags("hash", &c).Parse(args); err != nil {
		return exitUsage
	}
	_, snap, issues, err := a.build(c)
	if err != nil {
		fmt.Fprintf(a.out, "shj-cfg hash: %v\n", err)
		return exitUsage
	}
	fmt.Fprintf(a.out, "config_hash %s\nconfig_version %s\n", snap.Hash(), snap.Version())
	for _, t := range snap.Tables() {
		fmt.Fprintf(a.out, "%s\t%s\n", snap.TableHash(t), t)
	}
	if len(issues) > 0 {
		fmt.Fprintf(a.out, "warning: %d schema problem(s); run shj-cfg check\n", len(issues))
	}
	return exitOK
}

func (a app) context(c common, reg *schema.Registry, snap *gamedata.Snapshot) (*check.Context, error) {
	targets, machines, err := check.LoadSupport(c.schema)
	if err != nil {
		return nil, err
	}
	scope, err := check.LoadScope(c.schema)
	if err != nil {
		return nil, err
	}
	return &check.Context{Snap: snap, Schemas: reg, Targets: targets, StateMachines: machines, Binders: checkbind.Binders(), Scope: scope}, nil
}
