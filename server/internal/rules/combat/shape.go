package combat

import (
	"math"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Hit shapes (skills.shape; WarningShape.kind). NONE has no hit area.
const (
	ShapeSingle = "SINGLE"
	ShapeCircle = "CIRCLE"
	ShapeSector = "SECTOR"
	ShapeRect   = "RECT"
)

const (
	fullTurnMdeg = 360_000
	mdegPerRad   = 180_000 / math.Pi
	// rectUnit is the length of the integer facing vector of a rectangle;
	// with sizes up to maxShapeMM every product below fits in int64.
	rectUnit   = 1 << 14
	maxShapeMM = 100_000
)

// Shape is a hit area on the map plane in integer millimetres (P1-A10,
// 05 §4.4 "几何命中"). Facing is in millidegrees, 0 = +x,
// counter-clockwise (the protocol's Direction). The runtime (world/combat)
// and the timeline kernel (P1-A21) judge hits with this one function.
//
//   - SINGLE: the target within Radius of Origin (0 = not limited).
//   - CIRCLE: within Radius of Origin.
//   - SECTOR: within Radius of the apex Origin and within AngleMdeg/2 of
//     Facing (AngleMdeg is the full angle).
//   - RECT: a short side's midpoint at Origin, Length along Facing, Width
//     across it.
//
// Boundaries count as inside. Sizes above 100 m are not supported.
type Shape struct {
	Kind      string
	Origin    geom.Pt
	Facing    uint32
	Radius    int64
	Length    int64
	Width     int64
	AngleMdeg uint32
}

// Contains reports whether p lies in the shape.
func (s Shape) Contains(p geom.Pt) bool {
	switch s.Kind {
	case ShapeSingle:
		return s.Radius <= 0 || geom.InCircle(s.Origin, s.Radius, p)
	case ShapeCircle:
		return geom.InCircle(s.Origin, s.Radius, p)
	case ShapeSector:
		return s.inSector(p)
	case ShapeRect:
		return s.inRect(p)
	}
	return false
}

func (s Shape) inSector(p geom.Pt) bool {
	if !geom.InCircle(s.Origin, s.Radius, p) {
		return false
	}
	if p == s.Origin || s.AngleMdeg >= fullTurnMdeg {
		return true
	}
	d := geom.Sub(p, s.Origin)
	a := int64(math.Round(math.Atan2(float64(d.Y), float64(d.X)) * mdegPerRad))
	diff := (a - int64(s.Facing)) % fullTurnMdeg
	if diff < 0 {
		diff += fullTurnMdeg
	}
	diff = min(diff, fullTurnMdeg-diff)
	return 2*diff <= int64(s.AngleMdeg)
}

func (s Shape) inRect(p geom.Pt) bool {
	if s.Length < 0 || s.Width < 0 || s.Length > maxShapeMM || s.Width > maxShapeMM {
		return false
	}
	d := geom.Sub(p, s.Origin)
	if d.X*d.X+d.Y*d.Y > s.Length*s.Length+s.Width*s.Width {
		return false
	}
	sin, cos := math.Sincos(float64(s.Facing) / mdegPerRad)
	f := geom.Pt{X: int64(math.Round(cos * rectUnit)), Y: int64(math.Round(sin * rectUnit))}
	n := geom.Dot(f, f)
	along := geom.Dot(d, f)
	across := f.X*d.Y - f.Y*d.X
	return along >= 0 && along*along <= s.Length*s.Length*n && 4*across*across <= s.Width*s.Width*n
}
