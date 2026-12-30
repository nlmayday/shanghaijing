// Command shj-mapbake bakes map sources (P1-D02; data/maps/README.md §4,
// §5): for each data/maps/<map_id>/map.yaml it validates the map schema, runs
// the geometry and level-design checks and writes
//
//	<out>/<map_id>/map.bake.json   bake product (server and client read it)
//	<out>/<map_id>/map.probes.json boundary probes (README §5.1)
//	<out>/<map_id>/map.debug.svg   white-box debug picture
//
// Usage:
//
//	shj-mapbake [-maps data/maps] [-out dist/maps] [-config data/config]
//	            [-schema data/schema] [-distance auto|on|off] [map_id ...]
//
// Without map IDs every map is baked. Distance rules, walking-time limits
// included, come from the WORLD-MAP-RULES-V1 parameter set (walking speed
// from CLASS-BASE-STATS-V1); -distance auto (default) switches them
// off for test_ sample maps only (a map typed TEST_RANGE keeps them). A map that fails loses its old outputs, so
// nothing stale is left to load. Probe segments come from the map source's
// probe_segments (DEC-2026-111①); expected.probes.json is never read. Props
// and markers whose art <maps>/prop_footprints.yaml lists bake as blockers
// (P2-D18, README §2.7). After a full bake (no map IDs) the region exits of
// world/portals must pair up across the baked maps (P2-D05). Exit
// status: 0 all baked, 1 some map rejected, 2 usage or
// setup error.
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

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
)

const (
	exitOK       = 0
	exitRejected = 1
	exitUsage    = 2
)

func main() { os.Exit(run(os.Args[1:], os.Stderr)) }

type options struct {
	maps, out, config, schema, distance string
	ids                                 []string
}

func parse(args []string, out io.Writer) (options, error) {
	fs := flag.NewFlagSet("shj-mapbake", flag.ContinueOnError)
	fs.SetOutput(out)
	var o options
	fs.StringVar(&o.maps, "maps", "data/maps", "map source directory")
	fs.StringVar(&o.out, "out", "dist/maps", "output directory")
	fs.StringVar(&o.config, "config", "data/config", "configuration directory (distance rules)")
	fs.StringVar(&o.schema, "schema", "data/schema", "schema directory")
	fs.StringVar(&o.distance, "distance", "auto", "distance rules: auto (off for untyped test_ maps), on, off")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	switch o.distance {
	case "auto", "on", "off":
	default:
		return o, fmt.Errorf("-distance must be auto, on or off, not %q", o.distance)
	}
	o.ids = fs.Args()
	return o, nil
}

func run(args []string, out io.Writer) int {
	o, err := parse(args, out)
	if err != nil {
		fmt.Fprintln(out, "shj-mapbake:", err)
		return exitUsage
	}
	reg, rules, portals, err := setup(o)
	if err != nil {
		fmt.Fprintln(out, "shj-mapbake:", err)
		return exitUsage
	}
	ids := o.ids
	if len(ids) == 0 {
		if ids, err = allMaps(o.maps); err != nil {
			fmt.Fprintln(out, "shj-mapbake:", err)
			return exitUsage
		}
	}
	code := exitOK
	baked := map[string]*mapbake.Map{}
	for _, id := range ids {
		m, hash, err := bakeOne(o, reg, rules, id)
		if err != nil {
			fmt.Fprintf(out, "shj-mapbake: %s: %v\n", id, err)
			code = exitRejected
			if rmErr := removeOutputs(o.out, id); rmErr != nil {
				fmt.Fprintf(out, "shj-mapbake: %s: %v\n", id, rmErr)
			}
			continue
		}
		baked[id] = m
		fmt.Fprintf(out, "shj-mapbake: %s baked, content_hash %s\n", id, hash)
	}
	if len(o.ids) == 0 && code == exitOK {
		for _, is := range gatePairIssues(baked, portals) {
			fmt.Fprintf(out, "shj-mapbake: exits: %s\n", is)
			code = exitRejected
		}
	}
	return code
}

// setup loads the schemas, the distance rules and the region exits of
// world/portals (paired after a full bake, P2-D05).
func setup(o options) (*schema.Registry, mapbake.Rules, []mapbake.Portal, error) {
	reg, err := schema.Load(o.schema)
	if err != nil {
		return nil, mapbake.Rules{}, nil, err
	}
	snap, err := (&gamedata.Loader{Schemas: reg}).Load(o.config)
	if err != nil {
		return nil, mapbake.Rules{}, nil, fmt.Errorf("configuration: %w", err)
	}
	ps, ok := snap.ParamSet(mapbake.RulesParamSet)
	if !ok {
		return nil, mapbake.Rules{}, nil, fmt.Errorf("configuration has no parameter set %s", mapbake.RulesParamSet)
	}
	class, ok := snap.ParamSet(mapbake.ClassParamSet)
	if !ok {
		return nil, mapbake.Rules{}, nil, fmt.Errorf("configuration has no parameter set %s", mapbake.ClassParamSet)
	}
	rules, err := mapbake.RulesFromParams(ps, class)
	if err != nil {
		return nil, mapbake.Rules{}, nil, err
	}
	// Solid props (P2-D18): <maps>/prop_footprints.yaml, absent = none.
	if rules.Footprints, err = mapbake.LoadFootprints(o.maps); err != nil {
		return nil, mapbake.Rules{}, nil, fmt.Errorf("map sources: %w", err)
	}
	return reg, rules, mapbake.PortalsFromRows(snap.ActiveRows(mapbake.PortalTable)), nil
}

func allMaps(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("map sources: %w", err)
	}
	var ids []string
	for _, e := range entries {
		if _, err := os.Stat(filepath.Join(dir, e.Name(), mapsrc.SourceFile)); e.IsDir() && err == nil {
			ids = append(ids, e.Name())
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func bakeOne(o options, reg *schema.Registry, rules mapbake.Rules, id string) (*mapbake.Map, string, error) {
	dir := filepath.Join(o.maps, id)
	src, err := os.ReadFile(filepath.Join(dir, mapsrc.SourceFile))
	if err != nil {
		return nil, "", err
	}
	root, err := validate(reg, filepath.Join(dir, mapsrc.SourceFile), src, id)
	if err != nil {
		return nil, "", err
	}
	rules.Distance = o.distance == "on" || (o.distance == "auto" && !sampleMap(id, root))
	res, err := mapbake.Bake(src, rules)
	if err != nil {
		return nil, "", err
	}
	outDir := filepath.Join(o.out, id)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, "", err
	}
	for name, data := range map[string][]byte{mapbake.BakeFile: res.Bake, mapbake.ProbesFile: res.Probes, mapbake.DebugFile: res.Debug} {
		if err := writeAtomic(filepath.Join(outDir, name), data); err != nil {
			return nil, "", err
		}
	}
	return res.Map, contentHash(res.Bake), nil
}

// sampleMap reports a test_ sample map, which bakes without the distance
// rules: a map typed TEST_RANGE is a real map whatever its ID and keeps
// them (P1-D15 follow-up, 总指挥 2026-12-29).
func sampleMap(id string, root map[string]any) bool {
	return strings.HasPrefix(id, mapsrc.TestPrefix) && root["map_type"] != mapbake.TypeTestRange
}

// validate checks the map source against the map schema and returns its
// root mapping.
func validate(reg *schema.Registry, file string, src []byte, id string) (map[string]any, error) {
	doc, err := parseYAML(src)
	if err != nil {
		return nil, err
	}
	issues := reg.ValidateDocument(schema.MapDocument, filepath.ToSlash(file), doc)
	root, _ := doc.(map[string]any)
	if root["map_id"] != id {
		issues = append(issues, schema.Issue{Check: mapsrc.CheckSource, File: filepath.ToSlash(file), Path: "/map_id",
			Message: fmt.Sprintf("map_id %v differs from its directory %s", root["map_id"], id)})
	}
	if len(issues) == 0 {
		return root, nil
	}
	lines := make([]string, len(issues))
	for i, is := range issues {
		lines[i] = is.String()
	}
	return nil, errors.New("schema:\n" + strings.Join(lines, "\n"))
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func removeOutputs(out, id string) error {
	for _, name := range []string{mapbake.BakeFile, mapbake.ProbesFile, mapbake.DebugFile} {
		if err := os.Remove(filepath.Join(out, id, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
