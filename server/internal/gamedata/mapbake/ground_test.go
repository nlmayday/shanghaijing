package mapbake

import (
	"encoding/json"
	"strings"
	"testing"
)

// DEC-2026-149: the optional ground layer of a map source. The bake carries
// it as written for the client to tile; nothing on the server reads it.

const groundOK = `ground:
  default: grass
  areas:
    - {material: stone, polygon: [[1, 1], [1, 5], [5, 5], [5, 1]]}
  paths:
    - {material: dirt, width_m: 3.5, points: [[14, 14], [20, 14], [20, 30]]}
`

func withGround(t *testing.T, ground string) string {
	t.Helper()
	return edit(t, baseMap, "blockers:\n", ground+"blockers:\n")
}

type groundProduct struct {
	Ground *struct {
		Default string `json:"default"`
		Areas   []struct {
			Material string     `json:"material"`
			Polygon  [][2]int64 `json:"polygon_mm"`
		} `json:"areas"`
		Paths []struct {
			Material string     `json:"material"`
			Width    int64      `json:"width_mm"`
			Points   [][2]int64 `json:"points_mm"`
		} `json:"paths"`
	} `json:"ground"`
	NavmeshVersion int64 `json:"navmesh_version"`
}

func bakeGround(t *testing.T, src string) (groundProduct, []byte) {
	t.Helper()
	res, err := Bake([]byte(src), Rules{})
	if err != nil {
		t.Fatal(err)
	}
	var p groundProduct
	if err := json.Unmarshal(res.Bake, &p); err != nil {
		t.Fatal(err)
	}
	return p, res.Bake
}

func TestGroundCarriedIntoProduct(t *testing.T) {
	p, _ := bakeGround(t, withGround(t, groundOK))
	if p.Ground == nil {
		t.Fatal("product has no ground layer")
	}
	g := p.Ground
	if g.Default != "grass" || len(g.Areas) != 1 || len(g.Paths) != 1 {
		t.Fatalf("ground %+v", g)
	}
	// Source is clockwise; polygons are normalised counter-clockwise like the others (first vertex kept).
	if g.Areas[0].Material != "stone" || len(g.Areas[0].Polygon) != 4 || g.Areas[0].Polygon[0] != [2]int64{1000, 1000} ||
		g.Areas[0].Polygon[1] != [2]int64{5000, 1000} {
		t.Errorf("area %+v", g.Areas[0])
	}
	pa := g.Paths[0]
	if pa.Material != "dirt" || pa.Width != 3500 || len(pa.Points) != 3 || pa.Points[2] != [2]int64{20000, 30000} {
		t.Errorf("path %+v", pa)
	}
}

func TestGroundDefaultsToGrass(t *testing.T) {
	p, _ := bakeGround(t, withGround(t, "ground:\n  paths:\n    - {material: dirt, width_m: 2, points: [[14, 14], [20, 14]]}\n"))
	if p.Ground == nil || p.Ground.Default != "grass" {
		t.Fatalf("ground %+v, want default grass", p.Ground)
	}
}

// Without a ground layer the product has no ground key (existing hashes stay);
// with one, the content hash moves but the navmesh version does not (the
// layer is not geometry).
func TestGroundChangesHashNotNavmesh(t *testing.T) {
	plain, plainBytes := bakeGround(t, baseMap)
	if plain.Ground != nil {
		t.Fatal("map without ground got a ground key")
	}
	withG, withBytes := bakeGround(t, withGround(t, groundOK))
	if string(plainBytes) == string(withBytes) {
		t.Fatal("ground layer does not reach the content hash")
	}
	if plain.NavmeshVersion != withG.NavmeshVersion {
		t.Errorf("navmesh_version %d vs %d", plain.NavmeshVersion, withG.NavmeshVersion)
	}
}

func TestGroundDoesNotTouchTheGrid(t *testing.T) {
	var a, b struct {
		Grid map[string]any `json:"grid"`
	}
	_, x := bakeGround(t, baseMap)
	_, y := bakeGround(t, withGround(t, groundOK))
	if err := json.Unmarshal(x, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(y, &b); err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(a.Grid)
	jb, _ := json.Marshal(b.Grid)
	if string(ja) != string(jb) {
		t.Error("ground layer changed the navigation grid")
	}
}

func TestGroundChecks(t *testing.T) {
	cases := []struct {
		name, ground string
	}{
		{"area vertex outside the map", "ground:\n  areas:\n    - {material: stone, polygon: [[50, 50], [70, 50], [70, 55]]}\n"},
		{"path point outside the map", "ground:\n  paths:\n    - {material: dirt, width_m: 3, points: [[10, 10], [61, 10]]}\n"},
		{"self-intersecting area", "ground:\n  areas:\n    - {material: stone, polygon: [[1, 1], [5, 5], [5, 1], [1, 5]]}\n"},
	}
	for _, c := range cases {
		is := Check(mustParse(t, withGround(t, c.ground)), Rules{})
		if !hasIssue(is, CheckGround, "ground") {
			t.Errorf("%s: want MAP-GROUND on ground, got %v", c.name, is)
		}
	}
}

// Parse rejects what the schema would: unknown material, no positive width.
func TestGroundParseRejectsBadValues(t *testing.T) {
	for name, ground := range map[string]string{
		"unknown material": "ground:\n  paths:\n    - {material: lava, width_m: 3, points: [[1, 1], [5, 5]]}\n",
		"zero width":       "ground:\n  paths:\n    - {material: dirt, width_m: 0, points: [[1, 1], [5, 5]]}\n",
		"bad default":      "ground:\n  default: lava\n",
	} {
		if _, err := Parse([]byte(withGround(t, ground))); err == nil {
			t.Errorf("%s: parsed without error", name)
		}
	}
}

// The w02 marsh materials (ENV_W02_MARSH_ATLAS_V001) are client-only like the
// city paving: they parse and carry into the product, and an unknown material
// is refused with a message that names the whole allowed set.
func TestGroundMarshMaterials(t *testing.T) {
	marsh := []string{"dry", "mud", "bank", "bog", "deep"}
	for _, m := range marsh {
		src := withGround(t, "ground:\n  areas:\n    - {material: "+m+", polygon: [[1, 1], [1, 5], [5, 5], [5, 1]]}\n"+
			"  paths:\n    - {material: "+m+", width_m: 2, points: [[14, 14], [20, 14]]}\n")
		p, _ := bakeGround(t, src)
		if p.Ground == nil || p.Ground.Areas[0].Material != m || p.Ground.Paths[0].Material != m {
			t.Errorf("%s: not carried into the product: %+v", m, p.Ground)
		}
	}
	_, err := Parse([]byte(withGround(t, "ground:\n  default: lava\n")))
	if err == nil {
		t.Fatal("unknown material parsed")
	}
	for _, m := range append([]string{"grass", "dirt", "stone", "shallow_water", "street", "verge"}, marsh...) {
		if !strings.Contains(err.Error(), m) {
			t.Errorf("error does not name %q: %v", m, err)
		}
	}
}

// The w03 volcanic materials (赤炎山, 总指挥 2026-12-25 审过 W03 v1) are
// client-only too: they parse and carry into the product.
func TestGroundVolcanoMaterials(t *testing.T) {
	volcano := []string{"ash", "cinder", "basalt", "crust", "magma", "rift", "slab"}
	for _, m := range volcano {
		// Magma is never stood on (MAP-POINT-WALKABLE): as the default it
		// would put the fixture's spawn points on it, so it is carried
		// through the area and path only.
		def := m
		if m == "magma" {
			def = "ash"
		}
		src := withGround(t, "ground:\n  default: "+def+"\n  areas:\n    - {material: "+m+", polygon: [[1, 1], [1, 5], [5, 5], [5, 1]]}\n"+
			"  paths:\n    - {material: "+m+", width_m: 2, points: [[14, 14], [20, 14]]}\n")
		p, _ := bakeGround(t, src)
		if p.Ground == nil || p.Ground.Default != def || p.Ground.Areas[0].Material != m || p.Ground.Paths[0].Material != m {
			t.Errorf("%s: not carried into the product: %+v", m, p.Ground)
		}
	}
	_, err := Parse([]byte(withGround(t, "ground:\n  default: lava\n")))
	if err == nil {
		t.Fatal("unknown material parsed")
	}
	for _, m := range volcano {
		if !strings.Contains(err.Error(), m) {
			t.Errorf("error does not name %q: %v", m, err)
		}
	}
}

// The w02 plank road (ENV_W02_MARSH_ATLAS_V001 row 6) is walkable paint like
// the rest of the ground layer: it parses, carries into the product, never
// touches the navigation grid, never adds a slow zone, and the unknown-value
// refusal still names it.
func TestGroundPlankMaterial(t *testing.T) {
	src := withGround(t, "ground:\n  default: shallow_water\n  areas:\n    - {material: plank, polygon: [[1, 1], [1, 5], [5, 5], [5, 1]]}\n"+
		"  paths:\n    - {material: plank, width_m: 3, points: [[14, 14], [20, 14]]}\n")
	p, _ := bakeGround(t, src)
	if p.Ground == nil || p.Ground.Areas[0].Material != "plank" || p.Ground.Paths[0].Material != "plank" {
		t.Fatalf("plank not carried into the product: %+v", p.Ground)
	}
	// Painting plank, over water or anywhere, is not walkability and not a slow zone.
	water := withGround(t, "ground:\n  default: shallow_water\n")
	var a, b struct {
		Grid      map[string]any   `json:"grid"`
		SlowZones []map[string]any `json:"slow_zones"`
	}
	_, x := bakeGround(t, water)
	_, y := bakeGround(t, src)
	if err := json.Unmarshal(x, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(y, &b); err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(a.Grid)
	jb, _ := json.Marshal(b.Grid)
	if string(ja) != string(jb) {
		t.Error("plank paint changed the navigation grid")
	}
	if len(b.SlowZones) != len(a.SlowZones) {
		t.Errorf("plank paint changed slow zones: %d vs %d", len(a.SlowZones), len(b.SlowZones))
	}
	_, err := Parse([]byte(withGround(t, "ground:\n  default: lava\n")))
	if err == nil || !strings.Contains(err.Error(), "plank") {
		t.Errorf("unknown material error should name plank: %v", err)
	}
	// The plank transitions are pairs of existing materials; each partner parses next to plank.
	for _, other := range []string{"shallow_water", "bank", "dry", "mud"} {
		pair := withGround(t, "ground:\n  default: "+other+"\n  paths:\n    - {material: plank, width_m: 3, points: [[14, 14], [20, 14]]}\n")
		if _, err := Parse([]byte(pair)); err != nil {
			t.Errorf("plank over %s: %v", other, err)
		}
	}
	for _, bad := range []string{"plank2", "Plank", "planks"} {
		if _, err := Parse([]byte(withGround(t, "ground:\n  default: "+bad+"\n"))); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}
