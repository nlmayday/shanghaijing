package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/contentreg"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
)

// document kinds: file suffix -> document schema (P0-S08).
var documentKinds = map[string]string{
	".testcase.yaml": "testcase/testcase",
	".loadout.yaml":  "testcase/loadout",
}

// skipDirs are never scanned for documents.
var skipDirs = map[string]bool{"node_modules": true, "dist": true, "design": true, "art": true, "reports": true}

// Document is one validated test-range document.
type Document struct {
	File     string          `json:"file"`
	Kind     string          `json:"kind"`
	Findings []check.Finding `json:"findings"`
}

type checkReport struct {
	check.Report
	Blocking     bool       `json:"blocking"`
	ValidationID string     `json:"validation_id,omitempty"`
	Documents    []Document `json:"documents"`
	// Registry lists the behaviour and handler keys this phase reaches
	// that no content package registers (cast.CheckRegistryCreatable over
	// the registry shj-gameserver assembles; P1-F02).
	Registry []check.Finding `json:"registry"`
}

// registryFindings checks the configuration's behaviour and handler keys
// against the content registry (P1-A17 follow-up ⑥).
func registryFindings(snap bind.Source) ([]check.Finding, error) {
	reg, err := contentreg.New()
	if err != nil {
		return nil, err
	}
	out := []check.Finding{}
	if err := cast.CheckRegistryCreatable(snap, reg); err != nil {
		out = append(out, check.Finding{Check: "CONTENT-REGISTRY", Message: err.Error(), Blocking: true})
	}
	return out, nil
}

func (a app) runCheck(args []string) int {
	var c common
	fs := a.flags("check", &c)
	root := fs.String("root", ".", "repository root scanned for *.testcase.yaml and *.loadout.yaml")
	release := fs.Bool("release", false, "publication mode: CFG-CHK-013 and references into empty tables block")
	jsonOut := fs.String("json", "", "also write the machine-readable report to this file")
	textCatalog := fs.String("text", "", "localization keys and asset IDs ({keys: [...], resources: [...]}) for CFG-CHK-011")
	scopeFile := fs.String("scope", "", "stage scope list (default <schema>/"+check.ScopeFile+"; \"none\" runs without a scope)")
	mapsDir := fs.String("maps", "", "map sources (default <root>/data/maps; data/maps/README.md)")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	reg, snap, issues, err := a.build(c)
	if err != nil {
		fmt.Fprintf(a.out, "shj-cfg check: %v\n", err)
		return exitUsage
	}
	ctx, err := a.context(c, reg, snap)
	if err != nil {
		fmt.Fprintf(a.out, "shj-cfg check: %v\n", err)
		return exitUsage
	}
	switch *scopeFile {
	case "":
	case "none":
		ctx.Scope = nil
	default:
		if ctx.Scope, err = check.LoadScopeFile(*scopeFile); err != nil {
			fmt.Fprintf(a.out, "shj-cfg check: %v\n", err)
			return exitUsage
		}
	}
	ctx.Release = *release || snap.Identity().Release
	if *textCatalog != "" {
		if ctx.Text, err = check.LoadTextCatalog(*textCatalog); err != nil {
			fmt.Fprintf(a.out, "shj-cfg check: %v\n", err)
			return exitUsage
		}
	}
	if ctx.Text == nil && ctx.Scope != nil {
		ctx.Text = check.ScopeTextCatalog(ctx.Scope) // the stage's resource list; no key list yet
	}
	if ctx.Text != nil && ctx.Text.Fx == nil {
		// DEC-2026-153②: fx_ keys are checked against the fx registry.
		if ctx.Text.Fx, err = check.LoadFxRegistry(filepath.Join(c.schema, check.FxKeysFile)); err != nil {
			fmt.Fprintf(a.out, "shj-cfg check: %v\n", err)
			return exitUsage
		}
	}
	if *mapsDir == "" {
		*mapsDir = filepath.Join(*root, "data", "maps")
	}
	if ctx.Maps, err = mapsrc.Load(reg, *mapsDir); err != nil {
		fmt.Fprintf(a.out, "shj-cfg check: %v\n", err)
		return exitUsage
	}
	// P2-D13: the telemetry event registration list is checked for source
	// classification (CFG-X-EVENT-SOURCE); a root without it leaves the check off.
	if evPath := filepath.Join(*root, "server", "internal", "telemetry", "events.yaml"); fileExists(evPath) {
		if ctx.Events, err = check.LoadEvents(evPath); err != nil {
			fmt.Fprintf(a.out, "shj-cfg check: %v\n", err)
			return exitUsage
		}
	}
	ctx.IssuingValidation = true
	rep := checkReport{Report: check.Default().Run(ctx, issues)}
	rep.Documents, err = validateDocuments(reg, *root, c.schema)
	if err != nil {
		fmt.Fprintf(a.out, "shj-cfg check: %v\n", err)
		return exitUsage
	}
	if rep.Registry, err = registryFindings(snap); err != nil {
		fmt.Fprintf(a.out, "shj-cfg check: %v\n", err)
		return exitUsage
	}
	rep.Blocking = rep.Report.Blocking() || documentsFail(rep.Documents) || len(rep.Registry) > 0
	if !rep.Blocking {
		rep.ValidationID = fmt.Sprintf("VAL-%s-%s", snap.Hash()[:12], a.clock.Now().UTC().Format("20060102T150405Z"))
	}
	a.printCheck(rep)
	if *jsonOut != "" {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err == nil {
			err = os.WriteFile(*jsonOut, append(b, '\n'), 0o644)
		}
		if err != nil {
			fmt.Fprintf(a.out, "shj-cfg check: write %s: %v\n", *jsonOut, err)
			return exitUsage
		}
	}
	if rep.Blocking {
		return exitFail
	}
	return exitOK
}

func (a app) printCheck(rep checkReport) {
	rep.Report.WriteText(a.out)
	fmt.Fprintf(a.out, "\n试验场用例与装配方案：%d 份\n", len(rep.Documents))
	for _, d := range rep.Documents {
		for _, f := range d.Findings {
			fmt.Fprintf(a.out, "  [阻塞] %s\n", f)
		}
	}
	fmt.Fprintf(a.out, "\n内容注册表（behavior_id、handler_id）：%s\n", map[bool]string{true: "全部已注册", false: "有未注册的键"}[len(rep.Registry) == 0])
	for _, f := range rep.Registry {
		fmt.Fprintf(a.out, "  [阻塞] %s\n", f)
	}
	if rep.Blocking {
		fmt.Fprintln(a.out, "\n结果：有阻塞级失败")
		return
	}
	fmt.Fprintf(a.out, "\n结果：通过\nvalidation_id: %s\n", rep.ValidationID)
}

func documentsFail(ds []Document) bool {
	for _, d := range ds {
		if len(d.Findings) > 0 {
			return true
		}
	}
	return false
}

// validateDocuments checks the two examples under <schema>/testcase/examples
// and every *.testcase.yaml / *.loadout.yaml under root against the document
// schemas (P0-S08).
func validateDocuments(reg *schema.Registry, root, schemaDir string) ([]Document, error) {
	files := map[string]string{
		filepath.Join(schemaDir, "testcase", "examples", "testcase.example.yaml"): "testcase/testcase",
		filepath.Join(schemaDir, "testcase", "examples", "loadout.example.yaml"):  "testcase/loadout",
	}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (strings.HasPrefix(d.Name(), ".") || skipDirs[d.Name()]) {
				return filepath.SkipDir
			}
			return nil
		}
		for suffix, kind := range documentKinds {
			if strings.HasSuffix(d.Name(), suffix) {
				files[p] = kind
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", root, err)
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	out := make([]Document, 0, len(paths))
	for _, p := range paths {
		out = append(out, validateDocument(reg, p, files[p]))
	}
	return out, nil
}

func validateDocument(reg *schema.Registry, path, kind string) Document {
	d := Document{File: filepath.ToSlash(path), Kind: kind, Findings: []check.Finding{}}
	src, err := os.ReadFile(path)
	if err == nil {
		var doc any
		if doc, err = yamlx.Parse(src); err == nil {
			for _, is := range reg.ValidateDocument(kind, d.File, doc) {
				d.Findings = append(d.Findings, check.Finding{Check: "TESTCASE", File: is.File, Path: is.Path, Message: is.Message, Blocking: true})
			}
			return d
		}
	}
	d.Findings = append(d.Findings, check.Finding{Check: "TESTCASE", File: d.File, Message: err.Error(), Blocking: true})
	return d
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
