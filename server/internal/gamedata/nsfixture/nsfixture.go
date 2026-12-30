// Package nsfixture is the test configuration fixture of the NPC service
// acceptance cases NS-01, NS-05, NS-06 and NS-13 (02_requirements/24§12;
// P2-D06): one 昆仑驿 shop offer (昆仑玉砂, 100 spirit stone) and the 昆仑驿
// routes (from 青丘 behind the 昆仑驿 waystone, 200; back to 山海城, 50), with
// the stand-in map, waystone, NPCs, services and item template they need.
//
// The rows live under config/ in this package, split by table the way the
// loader merges a table from several files (<domain>/<table>/<file>.yaml).
// Every row applies to the test environment only (environment_scope [test])
// and never enters data/config: a test copies the formal configuration and
// the fixture into a temporary directory with Assemble and loads that.
package nsfixture

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

//go:embed config
var files embed.FS

// Fixture object IDs the NS cases use.
const (
	MapKunlun         = "ns_kl01"
	WaystoneKunlun    = "lm_ns_kl_waystone"
	OfferKunlunRefine = "offer_ns_kl_ref_hs" // NS-01
	RouteToKunlun     = "route_ns_qh_kl"     // NS-05, NS-06
	RouteKunlunCity   = "route_ns_kl_city"   // NS-13
	ShopKunlun        = "svc_ns_kl_04_shop"
	TransportKunlun   = "svc_ns_kl_02_transport"
)

// Tables are the configuration tables the fixture adds rows to.
var Tables = []string{"world/maps", "world/landmarks", "item/item_templates", "npc/npcs", "npc/shops", "npc/offers", "npc/transport"}

var ids = []string{MapKunlun, WaystoneKunlun, "mat_ref_hs", "npc_ns_kl_04", "npc_ns_kl_02", ShopKunlun, TransportKunlun,
	OfferKunlunRefine, RouteToKunlun, RouteKunlunCity}

// IsFixtureID reports whether id is a row of the fixture.
func IsFixtureID(id string) bool { return slices.Contains(ids, id) }

// Assemble copies the configuration directory configDir and then the fixture
// rows into dst (which must exist), ready for gamedata.Loader.Load(dst).
func Assemble(configDir, dst string) error {
	if err := os.CopyFS(dst, os.DirFS(configDir)); err != nil {
		return fmt.Errorf("nsfixture: copy %s: %w", configDir, err)
	}
	sub, err := fs.Sub(files, "config")
	if err != nil {
		return fmt.Errorf("nsfixture: %w", err)
	}
	return fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(sub, p)
		if err != nil {
			return fmt.Errorf("nsfixture: %w", err)
		}
		out := filepath.Join(dst, filepath.FromSlash(p))
		if _, err := os.Stat(out); err == nil {
			return fmt.Errorf("nsfixture: %s already exists in %s", p, configDir)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fmt.Errorf("nsfixture: %w", err)
		}
		if err := os.WriteFile(out, b, 0o644); err != nil {
			return fmt.Errorf("nsfixture: %w", err)
		}
		return nil
	})
}
