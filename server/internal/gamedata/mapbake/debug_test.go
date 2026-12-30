package mapbake

import (
	"html"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// The white-box debug picture keeps its labels readable: no two label boxes
// overlap (labels that had to move get a leader line back to their anchor).
var svgText = regexp.MustCompile(`<text x="([0-9.]+)" y="([0-9.]+)"[^>]*>([^<]*)</text>`)

type labelBox struct {
	text                   string
	minX, minY, maxX, maxY float64
}

// labelBoxes estimates each label's box: 10 px font, 6 px per character,
// baseline at y.
func labelBoxes(t *testing.T, svg []byte) []labelBox {
	t.Helper()
	var out []labelBox
	for _, m := range svgText.FindAllSubmatch(svg, -1) {
		x, errX := strconv.ParseFloat(string(m[1]), 64)
		y, errY := strconv.ParseFloat(string(m[2]), 64)
		if errX != nil || errY != nil {
			t.Fatalf("bad label position %q", m[0])
		}
		text := html.UnescapeString(string(m[3]))
		out = append(out, labelBox{text, x, y - 10, x + 6*float64(len(text)), y})
	}
	return out
}

func TestDebugLabelsDoNotOverlap(t *testing.T) {
	for _, src := range []string{baseMap, string(readFile(t, filepath.Join(w01Dir, "map.yaml"))),
		string(readFile(t, filepath.Join(sampleDir, "map.yaml")))} {
		m := mustParse(t, src)
		boxes := labelBoxes(t, DebugSVG(m))
		if len(boxes) == 0 {
			t.Fatalf("%s: no labels", m.ID)
		}
		for i, a := range boxes {
			for _, b := range boxes[i+1:] {
				if a.minX < b.maxX && b.minX < a.maxX && a.minY < b.maxY && b.minY < a.maxY {
					t.Errorf("%s: labels %q and %q overlap", m.ID, a.text, b.text)
				}
			}
		}
	}
}

// The walkthrough picture shows every slow zone (03_content/10§3.2 深泽区,
// P2-D05 主持人走查): each is drawn and labelled "<id> SLOW".
func TestDebugDrawsSlowZones(t *testing.T) {
	m := mustParse(t, string(readFile(t, filepath.Join(w01Dir, "..", "w02", "map.yaml"))))
	if len(m.SlowZones) == 0 {
		t.Fatal("w02 has no slow zones to draw")
	}
	labels := map[string]bool{}
	for _, b := range labelBoxes(t, DebugSVG(m)) {
		labels[b.text] = true
	}
	for _, z := range m.SlowZones {
		if !labels[z.ID+" SLOW"] {
			t.Errorf("slow zone %s not labelled %q", z.ID, z.ID+" SLOW")
		}
	}
}
