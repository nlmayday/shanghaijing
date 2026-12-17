package mapbake

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// Solid props (P2-D18, data/maps/README.md §2.7): the footprint table
// data/maps/prop_footprints.yaml, keyed by art_id, makes every prop whose art
// it lists, and every enabled marker carrying such an art_id, a blocker with
// the id prop:<prop or marker id>. The bake appends them after the source
// blockers, sorted by id, so they reach the edge table, the grid and every
// check like any other blocker.

const (
	propBlockerPrefix = "prop:"
	footprintFormat   = 1
)

// Footprint shapes.
const (
	ShapeRect   = "rect"   // size_m [E, N], optional offset_m: footprint centre minus anchor
	ShapeStrip  = "strip"  // run pieces only: along the piece's segment, spacing long
	ShapeCorner = "corner" // run corners only: an L along the two segments it joins
)

// Footprint is one row of the table, in millimetres.
type Footprint struct {
	Shape     string
	Size      Pt // rect: east, north
	Offset    Pt // rect: footprint centre minus the anchor
	Thickness int64
	Arm       int64
}

// Footprints maps art_id to its footprint.
type Footprints map[string]Footprint

// footprintKeys are the keys each shape takes besides art_id and shape.
var footprintKeys = map[string]map[string]bool{
	ShapeRect:   {"size_m": true, "offset_m": true},
	ShapeStrip:  {"thickness_m": true},
	ShapeCorner: {"arm_m": true, "thickness_m": true},
}

// LoadFootprints reads <mapsDir>/prop_footprints.yaml. A directory without
// the file has no solid props (nil, like an absent ground layer); a file
// that does not parse is an error.
func LoadFootprints(mapsDir string) (Footprints, error) {
	src, err := os.ReadFile(filepath.Join(mapsDir, mapsrc.FootprintsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", mapsrc.FootprintsFile, err)
	}
	return ParseFootprints(src)
}

// ParseFootprints reads the footprint table. It checks the form itself (the
// game server loads it without the schema registry): shapes, required and
// stray keys, positive lengths, art_id unique.
func ParseFootprints(src []byte) (Footprints, error) {
	doc, err := yamlx.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", mapsrc.FootprintsFile, err)
	}
	root, ok := doc.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: not a mapping", mapsrc.FootprintsFile)
	}
	if v, _ := root["format_version"].(int64); v != footprintFormat {
		return nil, fmt.Errorf("%s: format_version %v, want %d", mapsrc.FootprintsFile, root["format_version"], footprintFormat)
	}
	rows, ok := root["footprints"].([]any)
	if !ok {
		return nil, fmt.Errorf("%s: footprints list missing", mapsrc.FootprintsFile)
	}
	out := Footprints{}
	for i, it := range rows {
		art, f, err := footprintRow(it)
		if err != nil {
			return nil, fmt.Errorf("%s: footprints[%d]: %w", mapsrc.FootprintsFile, i, err)
		}
		if _, dup := out[art]; dup {
			return nil, fmt.Errorf("%s: footprints[%d]: art_id %s repeats", mapsrc.FootprintsFile, i, art)
		}
		out[art] = f
	}
	return out, nil
}

func footprintRow(it any) (string, Footprint, error) {
	o, ok := it.(map[string]any)
	if !ok {
		return "", Footprint{}, errors.New("not a mapping")
	}
	art, _ := o["art_id"].(string)
	if art == "" {
		return "", Footprint{}, errors.New("art_id missing")
	}
	f := Footprint{}
	f.Shape, _ = o["shape"].(string)
	keys, ok := footprintKeys[f.Shape]
	if !ok {
		return art, f, fmt.Errorf("%s: shape %v is not rect, strip or corner", art, o["shape"])
	}
	for k := range o {
		if k != "art_id" && k != "shape" && !keys[k] {
			return art, f, fmt.Errorf("%s: key %s does not go with shape %s", art, k, f.Shape)
		}
	}
	var err error
	switch f.Shape {
	case ShapeRect:
		if f.Size, err = pairMM(o["size_m"], true); err != nil {
			return art, f, fmt.Errorf("%s: size_m %w", art, err)
		}
		if _, has := o["offset_m"]; has {
			if f.Offset, err = pairMM(o["offset_m"], false); err != nil {
				return art, f, fmt.Errorf("%s: offset_m %w", art, err)
			}
		}
	case ShapeCorner:
		if f.Arm, err = lengthMM(o["arm_m"]); err != nil {
			return art, f, fmt.Errorf("%s: arm_m %w", art, err)
		}
		fallthrough
	case ShapeStrip:
		if f.Thickness, err = lengthMM(o["thickness_m"]); err != nil {
			return art, f, fmt.Errorf("%s: thickness_m %w", art, err)
		}
	}
	return art, f, nil
}

func lengthMM(v any) (int64, error) {
	mm, ok := mapsrc.MM(v)
	if !ok || mm <= 0 {
		return 0, fmt.Errorf("%v is not a positive metre value with at most three decimals", v)
	}
	return mm, nil
}

func pairMM(v any, positive bool) (Pt, error) {
	xy, ok := v.([]any)
	if !ok || len(xy) != 2 {
		return Pt{}, fmt.Errorf("%v is not [east, north]", v)
	}
	var out [2]int64
	for i, c := range xy {
		mm, ok := mapsrc.MM(c)
		if !ok || (positive && mm <= 0) {
			return Pt{}, fmt.Errorf("%v: %v is not a metre value with at most three decimals (positive for a size)", v, c)
		}
		out[i] = mm
	}
	return pt(out[0], out[1]), nil
}

// addPropBlockers appends prop:<id> blockers for the props and enabled
// markers whose art the table lists, sorted by id. A shape that does not fit
// its piece (strip or corner outside a run, a slanted strip, a corner that
// is not a right angle between axis-aligned segments) is an error.
func addPropBlockers(m *Map, fp Footprints) error {
	if len(fp) == 0 {
		return nil
	}
	var out []Blocker
	for _, p := range m.Props {
		f, ok := fp[p.ArtID]
		if !ok {
			continue
		}
		poly, err := propPolygon(p, f)
		if err != nil {
			return fmt.Errorf("map %s: prop %s (%s): %w", m.ID, p.ID, p.ArtID, err)
		}
		out = append(out, Blocker{ID: propBlockerPrefix + p.ID, Polygon: poly})
	}
	for _, mk := range m.Markers {
		f, ok := fp[mk.ArtID]
		if !mk.Enabled || mk.ArtID == "" || !ok {
			continue
		}
		if f.Shape != ShapeRect {
			return fmt.Errorf("map %s: marker %s (%s): shape %s fits run pieces only", m.ID, mk.ID, mk.ArtID, f.Shape)
		}
		out = append(out, Blocker{ID: propBlockerPrefix + mk.ID, Polygon: rectFootprint(mk.Circle.C, f, false)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	m.Blockers = append(append([]Blocker(nil), m.Blockers...), out...)
	return nil
}

func propPolygon(p Prop, f Footprint) ([]Pt, error) {
	switch f.Shape {
	case ShapeRect:
		return rectFootprint(p.At, f, p.Mirror), nil
	case ShapeStrip:
		if p.spacing == 0 || p.corner {
			return nil, errors.New("a strip footprint fits straight run pieces only")
		}
		u, ok := axisUnit(p.dirA)
		if !ok {
			return nil, errors.New("strip piece on a slanted segment: draw blocking runs east–west or north–south")
		}
		a := addScaled(p.At, u, -(p.spacing / 2))
		b := addScaled(p.At, u, p.spacing-p.spacing/2)
		return stripRect(a, b, f.Thickness/2), nil
	default: // ShapeCorner
		if !p.corner {
			return nil, errors.New("a corner footprint fits run corners only")
		}
		u, okA := axisUnit(p.dirA)
		w, okB := axisUnit(p.dirB)
		if !okA || !okB || u.X*w.X+u.Y*w.Y != 0 {
			return nil, errors.New("corner footprint needs a right angle between east–west and north–south segments")
		}
		return cornerL(p.At, u, w, f.Arm, f.Thickness/2), nil
	}
}

// rectFootprint is the footprint rectangle of a rect piece anchored at at;
// mirror swaps east and north, the offset included.
func rectFootprint(at Pt, f Footprint, mirror bool) []Pt {
	size, off := f.Size, f.Offset
	if mirror {
		size, off = pt(size.Y, size.X), pt(off.Y, off.X)
	}
	x0, y0 := at.X+off.X-size.X/2, at.Y+off.Y-size.Y/2
	return []Pt{pt(x0, y0), pt(x0+size.X, y0), pt(x0+size.X, y0+size.Y), pt(x0, y0+size.Y)}
}

// axisUnit is the unit step of an east–west or north–south direction.
func axisUnit(d Pt) (Pt, bool) {
	switch {
	case d.X == 0 && d.Y != 0:
		return pt(0, sign(d.Y)), true
	case d.Y == 0 && d.X != 0:
		return pt(sign(d.X), 0), true
	}
	return Pt{}, false
}

func sign(v int64) int64 {
	if v < 0 {
		return -1
	}
	return 1
}

func addScaled(p, u Pt, k int64) Pt { return pt(p.X+u.X*k, p.Y+u.Y*k) }

// stripRect is the axis-aligned rectangle around the segment a–b, h on
// either side.
func stripRect(a, b Pt, h int64) []Pt {
	x0, x1 := min(a.X, b.X), max(a.X, b.X)
	y0, y1 := min(a.Y, b.Y), max(a.Y, b.Y)
	if a.Y == b.Y {
		y0, y1 = y0-h, y1+h
	} else {
		x0, x1 = x0-h, x1+h
	}
	return []Pt{pt(x0, y0), pt(x1, y0), pt(x1, y1), pt(x0, y1)}
}

// cornerL is the L of two arms from v along u and w, arm long and h on
// either side of each arm's centre line; the outer corner is filled.
func cornerL(v, u, w Pt, arm, h int64) []Pt {
	at := func(ku, kw int64) Pt { return pt(v.X+u.X*ku+w.X*kw, v.Y+u.Y*ku+w.Y*kw) }
	return []Pt{at(-h, -h), at(arm, -h), at(arm, h), at(h, h), at(h, arm), at(-h, arm)}
}
