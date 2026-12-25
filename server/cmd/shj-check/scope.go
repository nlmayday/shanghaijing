package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// pkgInfo is one Go package of the server module: Dir is relative to server/
// ("." for the module root package), Deps are the Dir values of the packages
// it imports, tests included.
type pkgInfo struct {
	Dir  string
	Deps []string
}

// scopeResult is the work make check-quick has to do for a change set.
type scopeResult struct {
	GoPkgs []string // "./dir" of the changed packages and everything that depends on them
	GoAll  bool     // the change reaches every Go package (go.mod, proto, data, Makefile)
	Web    bool     // the front end has to be checked
	Full   bool     // the branch's own change touched shared code: run the full make check
	NoRace []string // the GoPkgs that also run without -race
	// DataCheck: the change set touches data/ (config, schema, maps), so
	// make data-check runs (DEC-2026-153).
	DataCheck bool
	// SimFull: the branch's own change reaches the simulations (internal/sim,
	// rules, combat/loot/economy config), so Go tests run without -short and
	// the long sim cases run too (总指挥 2026-12-25).
	SimFull bool
}

const serverPrefix = "server/"

// goAllPaths are changes that can affect any Go package. data/ is read by
// tests; proto/ regenerates the Go types.
var goAllPaths = []string{"server/go.mod", "server/go.sum", "Makefile", "proto/", "data/"}

// webPaths are changes that need the TypeScript checks.
var webPaths = []string{"web/", "ops/", "e2e/", "proto/", "tools/assetpack/", "tools/placeholder/",
	"pnpm-lock.yaml", "pnpm-workspace.yaml", "package.json", "Makefile"}

// dataCheckPaths are changes that make check-quick run data-check.
var dataCheckPaths = []string{"data/"}

// fullTriggerPaths: when the branch's own change touches one of these,
// check-quick runs the full check (AGENTS.md section 3, step 5). Commits that
// only arrived with a rebase never trigger it (总指挥 2026-12-15): their authors
// checked them, and make check-main covers main.
var fullTriggerPaths = []string{"proto/", "server/internal/platform/", "server/internal/rules/",
	"server/go.mod", "Makefile", "web/budget.config.json"}

// simFullPaths: when the branch's own change touches one of these, check-quick
// runs Go tests without -short, so the long cases of internal/sim run too
// (总指挥 2026-12-25). They are the sim package, rules, and the combat, drop
// and economy config the simulations read: combat rules and builds, skills,
// class stats, monsters, loot, items, affixes, sets, souls, realm growth,
// currencies and tax, production costs, the monthly pass and the NPC shop
// prices; and the standing rewards (AGENTS §4: a change to standing output
// reruns the sims; 总指挥 2026-12-25): quest reward bundles, activity and
// achievement rewards. make check-main always runs the full sim.
var simFullPaths = []string{"server/internal/sim/", "server/internal/rules/",
	"data/config/combat/", "data/config/skill/", "data/config/class/", "data/config/monster/",
	"data/config/loot/", "data/config/item/", "data/config/affix/", "data/config/set/",
	"data/config/soul/", "data/config/realm/", "data/config/eco/", "data/config/prod/",
	"data/config/commerce/", "data/config/npc/shops.yaml", "data/config/npc/offers.yaml",
	"data/config/quest/", "data/config/activity/", "data/config/achieve/"}

func hasPathPrefix(file string, prefixes []string) bool {
	for _, p := range prefixes {
		if file == p || (strings.HasSuffix(p, "/") && strings.HasPrefix(file, p)) {
			return true
		}
	}
	return false
}

func anyPath(files, prefixes []string) bool {
	for _, f := range files {
		if hasPathPrefix(f, prefixes) {
			return true
		}
	}
	return false
}

// owner is the package directory a server/ file belongs to: the longest
// package Dir that is a prefix of the file's directory. Files directly in
// server/ belong to the root package only.
func owner(file string, dirs map[string]bool) (string, bool) {
	rel := strings.TrimPrefix(file, serverPrefix)
	for d := filepath.ToSlash(filepath.Dir(rel)); ; d = filepath.ToSlash(filepath.Dir(d)) {
		if dirs[d] {
			return d, true
		}
		if d == "." || d == "/" {
			return "", false
		}
	}
}

// computeScope maps the branch's own changed files (repository-relative) to the
// checks to run. incoming are the files changed by commits that arrived with a
// rebase; they are reported but add no work (总指挥 2026-12-15).
func computeScope(changed, incoming []string, pkgs []pkgInfo, noRace []string) scopeResult {
	r := scopeResult{
		GoAll: anyPath(changed, goAllPaths),
		Web:   anyPath(changed, webPaths),
		Full:  anyPath(changed, fullTriggerPaths),

		DataCheck: anyPath(changed, dataCheckPaths),
		SimFull:   anyPath(changed, simFullPaths),
	}
	dirs := map[string]bool{}
	dependents := map[string][]string{}
	for _, p := range pkgs {
		dirs[p.Dir] = true
		for _, d := range p.Deps {
			dependents[d] = append(dependents[d], p.Dir)
		}
	}
	seen := map[string]bool{}
	var queue []string
	for _, f := range changed {
		if !strings.HasPrefix(f, serverPrefix) {
			continue
		}
		if d, ok := owner(f, dirs); ok && !seen[d] {
			seen[d] = true
			queue = append(queue, d)
		}
	}
	for len(queue) > 0 {
		d := queue[0]
		queue = queue[1:]
		for _, up := range dependents[d] {
			if !seen[up] {
				seen[up] = true
				queue = append(queue, up)
			}
		}
	}
	for d := range seen {
		r.GoPkgs = append(r.GoPkgs, "./"+d)
		for _, nr := range noRace {
			if d == nr || strings.HasPrefix(d, nr+"/") {
				r.NoRace = append(r.NoRace, "./"+d)
				break
			}
		}
	}
	sort.Strings(r.GoPkgs)
	sort.Strings(r.NoRace)
	return r
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// printScope writes the result as shell/make assignments.
func printScope(out io.Writer, r scopeResult) {
	fmt.Fprintf(out, "GO_ALL=%d\nGO_PKGS=%s\nGO_NORACE=%s\nWEB=%d\nFULL=%d\nDATA_CHECK=%d\nSIM_FULL=%d\n",
		boolInt(r.GoAll), strings.Join(r.GoPkgs, " "), strings.Join(r.NoRace, " "), boolInt(r.Web), boolInt(r.Full), boolInt(r.DataCheck),
		boolInt(r.SimFull))
}

// listPackages reads the server module's package graph with go list.
func listPackages(serverDir string) ([]pkgInfo, error) {
	cmd := exec.Command("go", "list", "-json=Dir,ImportPath,Imports,TestImports,XTestImports", "./...")
	cmd.Dir = serverDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	mod, err := modulePath(serverDir)
	if err != nil {
		return nil, err
	}
	type listed struct {
		ImportPath                         string
		Imports, TestImports, XTestImports []string
	}
	rel := func(imp string) (string, bool) {
		if imp == mod {
			return ".", true
		}
		if strings.HasPrefix(imp, mod+"/") {
			return strings.TrimPrefix(imp, mod+"/"), true
		}
		return "", false
	}
	var pkgs []pkgInfo
	dec := json.NewDecoder(&stdout)
	for dec.More() {
		var l listed
		if err := dec.Decode(&l); err != nil {
			return nil, fmt.Errorf("go list output: %w", err)
		}
		dir, ok := rel(l.ImportPath)
		if !ok {
			continue
		}
		p := pkgInfo{Dir: dir}
		for _, group := range [][]string{l.Imports, l.TestImports, l.XTestImports} {
			for _, imp := range group {
				if d, ok := rel(imp); ok && d != dir {
					p.Deps = append(p.Deps, d)
				}
			}
		}
		pkgs = append(pkgs, p)
	}
	return pkgs, nil
}

// runScope: shj-check scope -files changed.txt [-incoming incoming.txt]
// [-norace dirs] [-repo ..]; prints the assignments of printScope.
func runScope(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("scope", flag.ContinueOnError)
	fs.SetOutput(out)
	repo := fs.String("repo", "..", "repository root")
	files := fs.String("files", "-", "changed files, one per line; - for stdin")
	incoming := fs.String("incoming", "", "files changed by commits that came in with a rebase (reported only; adds no work)")
	noRace := fs.String("norace", "", "comma-separated package dirs (relative to server/) that also run without -race")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	changed, err := readLines(*files)
	if err != nil {
		fmt.Fprintf(out, "scope: %v\n", err)
		return exitUsage
	}
	var inc []string
	if *incoming != "" {
		if inc, err = readLines(*incoming); err != nil {
			fmt.Fprintf(out, "scope: %v\n", err)
			return exitUsage
		}
	}
	var nr []string
	for _, d := range strings.Split(*noRace, ",") {
		if d = strings.TrimSpace(d); d != "" {
			nr = append(nr, d)
		}
	}
	pkgs, err := listPackages(filepath.Join(*repo, "server"))
	if err != nil {
		fmt.Fprintf(out, "scope: %v\n", err)
		return exitUsage
	}
	printScope(out, computeScope(changed, inc, pkgs, nr))
	return exitOK
}
