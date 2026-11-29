package mapbake

import (
	"fmt"
	"html"
	"strings"
)

// Debug picture scale and colours. This is a developer white-box view, not
// game UI, so it does not use the client tokens.
const (
	svgPxPerM  = 8
	svgBlocked = "#555555"
	svgBlocker = "#202020"
	svgSafe    = "#2e8b57"
	svgSpawn   = "#c0392b"
	svgRoute   = "#2471a3"
	svgPoint   = "#8e44ad"
	svgCamera  = "#d4ac0d"
	svgOff     = "#999999"
)

// DebugSVG draws the grid, blockers, safe zones, spawn circles, routes,
// points and camera zones with north up (P1-D02 white-box walkthrough).
func DebugSVG(m *Map) []byte {
	g := newGeom(m)
	gr := newGrid(m, g)
	d := &svg{h: m.Size.Y}
	w, h := px(m.Size.X), px(m.Size.Y)
	fmt.Fprintf(&d.b, `<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="0 0 %s %s">`+"\n", w, h, w, h)
	fmt.Fprintf(&d.b, `<title>%s</title><rect width="100%%" height="100%%" fill="#ffffff"/>`+"\n", html.EscapeString(m.ID))
	for i, ok := range gr.walk {
		if !ok {
			c := cellCentre(i%gr.cols, i/gr.cols)
			d.rect(Pt{c.X - cellMM/2, c.Y + cellMM/2}, cellMM, svgBlocked, 0.35)
		}
	}
	for _, z := range m.CameraZones {
		d.shape(z.ID, z.Shape, svgCamera, true)
	}
	for _, z := range m.SafeZones {
		d.shape(z.ID, z.Shape, svgSafe, false)
	}
	for _, b := range m.Blockers {
		d.shape(b.ID, Shape{Polygon: b.Polygon}, svgBlocker, false)
	}
	for _, s := range m.SpawnCircles {
		d.circle(s.ID, s.Circle, colourIf(s.Enabled, svgSpawn))
	}
	for _, r := range m.Routes {
		d.polyline(r.ID+" "+r.Type, r.Points, colourIf(r.Enabled, svgRoute))
	}
	for _, s := range append(append([]Spot(nil), m.SpawnPoints...), m.RespawnPoints...) {
		d.circle(s.ID, s.Circle, svgPoint)
	}
	for _, mk := range m.Markers {
		d.circle(mk.ID+" "+mk.Type, mk.Circle, colourIf(mk.Enabled, svgPoint))
	}
	d.b.WriteString("</svg>\n")
	return []byte(d.b.String())
}

func colourIf(on bool, c string) string {
	if on {
		return c
	}
	return svgOff
}

// px converts millimetres to picture pixels with three decimals.
func px(mm int64) string {
	v := mm * svgPxPerM
	return fmt.Sprintf("%d.%03d", v/1000, v%1000)
}

type svg struct {
	b strings.Builder
	h int64 // map height in mm: y flips so north is up
}

func (d *svg) xy(p Pt) string { return px(p.X) + "," + px(d.h-p.Y) }

func (d *svg) rect(topLeft Pt, side int64, fill string, op float64) {
	fmt.Fprintf(&d.b, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s" fill-opacity="%.2f"/>`+"\n",
		px(topLeft.X), px(d.h-topLeft.Y), px(side), px(side), fill, op)
}

func (d *svg) label(text string, at Pt, colour string) {
	fmt.Fprintf(&d.b, `<text x="%s" y="%s" font-size="10" fill="%s">%s</text>`+"\n",
		px(at.X), px(d.h-at.Y), colour, html.EscapeString(text))
}

func (d *svg) shape(id string, s Shape, colour string, dashed bool) {
	dash := ""
	if dashed {
		dash = ` stroke-dasharray="6 4"`
	}
	if s.Circle != nil {
		fmt.Fprintf(&d.b, `<circle cx="%s" cy="%s" r="%s" fill="%s" fill-opacity="0.15" stroke="%s"%s/>`+"\n",
			px(s.Circle.C.X), px(d.h-s.Circle.C.Y), px(s.Circle.R), colour, colour, dash)
		d.label(id, s.Circle.C, colour)
		return
	}
	pts := make([]string, len(s.Polygon))
	for i, p := range s.Polygon {
		pts[i] = d.xy(p)
	}
	fmt.Fprintf(&d.b, `<polygon points="%s" fill="%s" fill-opacity="0.25" stroke="%s"%s/>`+"\n",
		strings.Join(pts, " "), colour, colour, dash)
	if len(s.Polygon) > 0 {
		d.label(id, s.Polygon[0], colour)
	}
}

func (d *svg) circle(id string, c Circle, colour string) {
	d.shape(id, Shape{Circle: &c}, colour, false)
}

func (d *svg) polyline(id string, pts []Pt, colour string) {
	s := make([]string, len(pts))
	for i, p := range pts {
		s[i] = d.xy(p)
	}
	fmt.Fprintf(&d.b, `<polyline points="%s" fill="none" stroke="%s" stroke-width="2"/>`+"\n", strings.Join(s, " "), colour)
	if len(pts) > 0 {
		d.label(id, pts[0], colour)
	}
}
