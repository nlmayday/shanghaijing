package geom_test

import (
	"encoding/json"
	"flag"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// The wall-slide test vectors are the contract the server and the client
// predictor both check (总指挥 2026-12-08). Regenerate with
//
//	go test ./internal/rules/geom -run TestSlideVectors -update
//
// and review the diff: a changed want_um is a rule change on both sides.
var updateVectors = flag.Bool("update", false, "rewrite testdata/slide_vectors.json")

const vectorsPath = "testdata/slide_vectors.json"

type xy [2]int64

type vectorCase struct {
	Name     string `json:"name"`
	SizeMM   xy     `json:"size_mm"`
	Blockers [][]xy `json:"blockers"`
	FromUM   xy     `json:"from_um"`
	StepUM   xy     `json:"step_um"`
	Frames   int    `json:"frames"`
	WantUM   []xy   `json:"want_um"`
}

type vectorFile struct {
	Format      []string     `json:"format"`
	SkinUM      int64        `json:"skin_um"`
	MaxContacts int          `json:"max_contacts"`
	Cases       []vectorCase `json:"cases"`
}

var vectorFormat = []string{
	"Wall-slide test vectors (server/internal/rules/geom/slide.go). Units: size_mm and blockers in whole millimetres, from_um, step_um and want_um in micrometres.",
	"Walls: every blocker polygon's edges in order (vertex i to i+1, the last back to the first) plus the map's four borders (0,0)-(W,0), (W,0)-(W,H), (0,H)-(W,H), (0,0)-(0,H). Results do not depend on edge order or direction.",
	"Run: p = from_um; for each of frames: p = Slide(p, p + step_um); want_um[i] is p after frame i (exact).",
}

func toPt(v xy) geom.Pt { return geom.Pt{X: v[0], Y: v[1]} }

func (c vectorCase) walls() []geom.Seg {
	var polys [][]geom.Pt
	for _, b := range c.Blockers {
		var poly []geom.Pt
		for _, v := range b {
			poly = append(poly, toPt(v))
		}
		polys = append(polys, poly)
	}
	return edges(polys...)
}

func (c vectorCase) run() []xy {
	ps := frames(toPt(c.FromUM), toPt(c.StepUM), c.Frames, toPt(c.SizeMM), c.walls())
	out := make([]xy, len(ps))
	for i, p := range ps {
		out[i] = xy{p.X, p.Y}
	}
	return out
}

func TestSlideVectors(t *testing.T) {
	if *updateVectors {
		writeVectors(t)
	}
	b, err := os.ReadFile(vectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var f vectorFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if f.SkinUM != geom.SlideSkin || f.MaxContacts != geom.SlideMaxContacts || len(f.Cases) == 0 {
		t.Fatalf("vector file constants skin %d contacts %d, %d cases", f.SkinUM, f.MaxContacts, len(f.Cases))
	}
	for _, c := range f.Cases {
		got := c.run()
		if len(got) != len(c.WantUM) {
			t.Fatalf("%s: %d frames, file has %d", c.Name, len(got), len(c.WantUM))
		}
		for i := range got {
			if got[i] != c.WantUM[i] {
				t.Errorf("%s frame %d: %v, want %v", c.Name, i, got[i], c.WantUM[i])
				break
			}
		}
	}
}

func writeVectors(t *testing.T) {
	cases := vectorCases()
	for i := range cases {
		cases[i].WantUM = cases[i].run()
	}
	// One case per line: the header, then the cases.
	head, err := json.MarshalIndent(vectorFile{Format: vectorFormat, SkinUM: geom.SlideSkin, MaxContacts: geom.SlideMaxContacts}, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	b := append(head[:len(head)-len(`"cases": null`+"\n}")], []byte("\"cases\": [\n")...)
	for i, c := range cases {
		line, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		b = append(b, line...)
		if i < len(cases)-1 {
			b = append(b, ',')
		}
		b = append(b, '\n')
	}
	b = append(b, "]\n}"...)
	if err := os.MkdirAll(filepath.Dir(vectorsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vectorsPath, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func boxXY(x0, y0, x1, y1 int64) []xy { return []xy{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}} }

var (
	sizeBig = xy{1_000_000, 1_000_000}
	// w01 blk_qh_1 (data/maps/w01/map.yaml, metres × 1000).
	w01Cliff = []xy{{6000, 60_000}, {18_000, 62_000}, {20_000, 100_000}, {6000, 104_000}}
	// w01 camp fence south-west corner: prop-derived blockers (P2-D18,
	// data/maps/prop_footprints.yaml) prop:qh_fence_sw#4 (strip), #5 (corner
	// L) and #6 (strip), as the bake writes them (millimetres).
	w01FenceCorner = [][]xy{
		boxXY(10_000, 9800, 14_000, 10_200),
		{{9800, 9800}, {11_000, 9800}, {11_000, 10_200}, {10_200, 10_200}, {10_200, 11_000}, {9800, 11_000}},
		boxXY(9800, 10_000, 10_200, 14_000),
	}
)

func vectorCases() []vectorCase {
	var cs []vectorCase
	cs = append(cs, axisCases()...)
	cs = append(cs, slantCases()...)
	cs = append(cs, cornerCases()...)
	cs = append(cs, miscCases()...)
	return cs
}

func one(name string, size xy, blockers [][]xy, from, step xy, n int) vectorCase {
	return vectorCase{Name: name, SizeMM: size, Blockers: blockers, FromUM: from, StepUM: step, Frames: n}
}

func axisCases() []vectorCase {
	h := [][]xy{boxXY(0, 50_000, 1_000_000, 60_000)}
	v := [][]xy{boxXY(50_000, 0, 60_000, 1_000_000)}
	below, above := xy{20_000_000, 50_000_000 - skin}, xy{20_000_000, 60_000_000 + skin}
	left, right := xy{50_000_000 - skin, 20_000_000}, xy{60_000_000 + skin, 20_000_000}
	d := int64(176_777)
	return []vectorCase{
		one("axis horizontal below NE", sizeBig, h, below, xy{d, d}, 1),
		one("axis horizontal below NW", sizeBig, h, below, xy{-d, d}, 1),
		one("axis horizontal above SE", sizeBig, h, above, xy{d, -d}, 1),
		one("axis horizontal above SW", sizeBig, h, above, xy{-d, -d}, 1),
		one("axis vertical left NE", sizeBig, v, left, xy{d, d}, 1),
		one("axis vertical left SE", sizeBig, v, left, xy{d, -d}, 1),
		one("axis vertical right NW", sizeBig, v, right, xy{-d, d}, 1),
		one("axis vertical right SW", sizeBig, v, right, xy{-d, -d}, 1),
		one("axis approach from 100 mm, rest of the step slides", sizeBig, h, xy{10_000_000, 49_900_000}, xy{d, d}, 1),
		one("axis head-on stops", sizeBig, h, below, xy{0, 250_000}, 3),
		one("axis parallel on the skin", sizeBig, h, below, xy{-250_000, 0}, 3),
		one("axis push NE 40 frames from 2 m", sizeBig, h, xy{10_000_000, 48_000_000}, xy{d, d}, 40),
		one("start inside the skin, moving away", sizeBig, h, xy{10_000_000, 49_999_500}, xy{d, -d}, 2),
		one("start inside the skin, moving in", sizeBig, h, xy{10_000_000, 49_999_500}, xy{d, d}, 2),
	}
}

// slantCases: walls at 30°, 45° and 60°, the walker 2 µm outside the skin
// pushed in at −60°, −30°, 0° (head-on), 30° and 60° from the normal.
func slantCases() []vectorCase {
	var cs []vectorCase
	for _, w := range []struct {
		name string
		dir  xy
	}{{"30°", xy{86_603, 50_000}}, {"45°", xy{100_000, 100_000}}, {"60°", xy{50_000, 86_603}}} {
		ex, ey := float64(w.dir[0]), float64(w.dir[1])
		l := math.Hypot(ex, ey)
		nx, ny := ey/l, -ex/l
		h := float64(skin) * math.Max(ex, ey) / l
		from := xy{int64(math.Round(ex*2000 + nx*(h+2))), int64(math.Round(ey*2000 + ny*(h+2)))}
		tri := [][]xy{{{0, 0}, {w.dir[0] * 4, w.dir[1] * 4}, {0, w.dir[1] * 4}}}
		for _, inc := range []float64{-60, -30, 0, 30, 60} {
			a := math.Atan2(-ny, -nx) + inc*math.Pi/180
			step := xy{int64(math.Round(250_000 * math.Cos(a))), int64(math.Round(250_000 * math.Sin(a)))}
			cs = append(cs, one("slant "+w.name+" wall incidence "+itoa(inc), sizeBig, tri, from, step, 1))
		}
		a := math.Atan2(-ny, -nx) + 30*math.Pi/180
		far := xy{from[0] + int64(nx*2_000_000), from[1] + int64(ny*2_000_000)}
		step := xy{int64(math.Round(80_000 * math.Cos(a))), int64(math.Round(80_000 * math.Sin(a)))}
		cs = append(cs, one("slant "+w.name+" wall 30° push 120 frames of 80 mm from 2 m", sizeBig, tri, far, step, 120))
	}
	return cs
}

func cornerCases() []vectorCase {
	d := int64(176_777)
	return []vectorCase{
		one("inner corner right angle", sizeBig, [][]xy{boxXY(0, 50_000, 60_000, 60_000), boxXY(50_000, 0, 60_000, 60_000)},
			xy{45_000_000, 46_000_000}, xy{d, d}, 60),
		one("inner corner acute 60°", sizeBig, [][]xy{boxXY(0, 50_000, 100_000, 60_000), {{50_000, 50_000}, {30_000, 15_359}, {100_000, 0}}},
			xy{40_000_000, 45_000_000}, xy{250_000, 0}, 100),
		one("inner bend obtuse 135° slides on", sizeBig, [][]xy{{{0, 50_000}, {50_000, 50_000}, {100_000, 0}, {100_000, 100_000}, {0, 100_000}}},
			xy{40_000_000, 50_000_000 - skin}, xy{250_000, 0}, 120),
		one("convex corner rounded", sizeBig, [][]xy{boxXY(0, 50_000, 50_000, 60_000)}, xy{45_000_000, 50_000_000 - skin}, xy{d, d}, 100),
		one("diamond vertex head-on", sizeBig, [][]xy{{{50_000, 40_000}, {60_000, 50_000}, {50_000, 60_000}, {40_000, 50_000}}},
			xy{30_000_000, 50_000_000}, xy{250_000, 0}, 50),
	}
}

func miscCases() []vectorCase {
	d := int64(176_777)
	dense := [][]xy{
		boxXY(10_000, 12_000, 11_000, 20_000), {{12_000, 11_000}, {16_000, 12_500}, {12_500, 14_000}},
		boxXY(13_000, 15_000, 13_400, 19_000), {{14_000, 16_000}, {18_000, 16_500}, {17_000, 20_000}, {14_500, 18_000}},
		boxXY(19_000, 10_000, 19_800, 22_000), {{15_000, 21_000}, {18_500, 21_500}, {16_000, 23_000}},
	}
	return []vectorCase{
		one("dense polygons NE 300 frames", xy{40_000, 40_000}, dense, xy{8_000_000, 8_000_000}, xy{56_569, 56_569}, 300),
		one("dense polygons ENE 300 frames", xy{40_000, 40_000}, dense, xy{8_000_000, 17_000_000}, xy{75_000, 28_000}, 300),
		one("map west edge NW", xy{100_000, 100_000}, nil, xy{3_000_000, 50_000_000}, xy{-d, d}, 40),
		one("map south-west corner", xy{100_000, 100_000}, nil, xy{3_000_000, 3_000_000}, xy{-d, -d}, 40),
		one("w01 west cliff east face, client 80 mm frames SW", xy{220_000, 220_000}, [][]xy{w01Cliff},
			xy{21_000_000, 96_000_000}, xy{-56_569, -56_569}, 200),
		one("w01 west cliff east face, server 50 ms steps SW", xy{220_000, 220_000}, [][]xy{w01Cliff},
			xy{21_000_000, 96_000_000}, xy{-d, -d}, 200),
		one("w01 camp fence SW corner (prop blockers), client 80 mm frames SW", xy{220_000, 220_000}, w01FenceCorner,
			xy{13_000_000, 12_000_000}, xy{-56_569, -56_569}, 60),
		one("w01 camp fence SW corner (prop blockers), slide W along the south fence", xy{220_000, 220_000}, w01FenceCorner,
			xy{13_000_000, 10_300_000}, xy{-60_000, -20_000}, 60),
	}
}

func itoa(f float64) string {
	b, _ := json.Marshal(int(f))
	return string(b) + "°"
}
