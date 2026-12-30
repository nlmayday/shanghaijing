package nsfixture

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
)

var repoData = filepath.Join("..", "..", "..", "..", "data")

func load(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	dir := t.TempDir()
	if err := Assemble(filepath.Join(repoData, "config"), dir); err != nil {
		t.Fatal(err)
	}
	reg, err := schema.Load(filepath.Join(repoData, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC))}
	s, err := l.Load(dir)
	if err != nil {
		t.Fatalf("formal config with the NS fixture does not load: %v", err)
	}
	return s
}

// The fixture rows apply to the test environment only.
func TestFixtureRowsAreTestOnly(t *testing.T) {
	s := load(t)
	n := 0
	for _, table := range Tables {
		for _, r := range s.Rows(table) {
			id, _ := r["id"].(string)
			if !IsFixtureID(id) {
				continue
			}
			n++
			scope, _ := r["environment_scope"].([]any)
			if len(scope) != 1 || scope[0] != "test" {
				t.Errorf("%s %s: environment_scope %v, want [test]", table, id, scope)
			}
		}
	}
	if n == 0 {
		t.Fatal("no fixture rows loaded")
	}
}

// NS-01: buying one 昆仑玉砂 in 昆仑 costs 100 spirit stone (24§3.2:
// ceil(25 × 4.00)), bound, one of five per character per business day.
func TestNS01KunlunRefineSupplement(t *testing.T) {
	shops, err := bind.BindShops(load(t))
	if err != nil {
		t.Fatal(err)
	}
	o, ok := shops.Offer(OfferKunlunRefine)
	if !ok {
		t.Fatalf("offer %s missing", OfferKunlunRefine)
	}
	price, err := econ.ShopUnitPrice(o.BaseCost, o.Radicand)
	if err != nil {
		t.Fatal(err)
	}
	if price != 100 || !o.Bound || o.Limit != 5 || o.Reset != "BUSINESS_DAY" || o.TemplateID != "mat_ref_hs" {
		t.Errorf("%s: price %d bound %v limit %d %s item %s; want 100, bound, 5 per business day, mat_ref_hs",
			o.ID, price, o.Bound, o.Limit, o.Reset, o.TemplateID)
	}
}

// NS-05, NS-06: from 青丘 to 昆仑驿 needs the 昆仑驿 waystone and costs 200
// (24§6.1: ceil(50 × 4.00)). NS-13: 昆仑驿 back to 山海城 costs 50 whatever the
// realm (FIXED_ONE) and lands on the 驿站传送台.
func TestNS05NS06NS13KunlunRoutes(t *testing.T) {
	tr, err := bind.BindTransport(load(t))
	if err != nil {
		t.Fatal(err)
	}
	to, ok := tr.Route(RouteToKunlun)
	if !ok {
		t.Fatalf("route %s missing", RouteToKunlun)
	}
	fee, err := econ.TeleportFee(to.BaseCost, to.Radicand)
	if err != nil {
		t.Fatal(err)
	}
	if fee != 200 || !to.DiscoveryRequired || to.Landmark != WaystoneKunlun || to.Origin != "w01" {
		t.Errorf("%s: fee %d discovery %v landmark %s origin %s; want 200, the 昆仑驿 waystone, from w01",
			to.ID, fee, to.DiscoveryRequired, to.Landmark, to.Origin)
	}
	back, ok := tr.Route(RouteKunlunCity)
	if !ok {
		t.Fatalf("route %s missing", RouteKunlunCity)
	}
	fee, err = econ.TeleportFee(back.BaseCost, back.Radicand)
	if err != nil {
		t.Fatal(err)
	}
	if fee != 50 || back.Destination != "town01" || back.Spawn != "town_pad" {
		t.Errorf("%s: fee %d to %s spawn %s; want 50 to town01 town_pad", back.ID, fee, back.Destination, back.Spawn)
	}
}

// Without the fixture the formal configuration holds none of it.
func TestFormalConfigHasNoFixture(t *testing.T) {
	reg, err := schema.Load(filepath.Join(repoData, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC))}
	s, err := l.Load(filepath.Join(repoData, "config"))
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range Tables {
		for _, r := range s.Rows(table) {
			if id, _ := r["id"].(string); IsFixtureID(id) {
				t.Errorf("formal %s holds fixture row %s", table, id)
			}
		}
	}
}
