package timelinetest

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// FormalFileName is the generated manuals file in the timeline testdata.
const FormalFileName = "formal_manuals.json"

// FormalFile is formal_manuals.json: the manuals as gamedata/bind binds
// them from data/config, at Realm (04 §9.1 counts the nodes through 金丹),
// and the formal status dictionary.
type FormalFile struct {
	Note     string
	Realm    build.RealmID
	Statuses []combat.StatusDef
	Manuals  []FormalManual
}

// FormalManual is one manual of FormalFile.
type FormalManual struct {
	Manual       build.ManualID
	Class        build.ClassID
	Static       num.RatioFP // 04 §9.1 coefficient per second (COMBAT-MATRIX-V1 rotation.static)
	Basic        skill.Contract
	Bar          []skill.Contract // 23 §5 standard bar
	Mechanics    timeline.Mechanics
	AssumeTarget []string
}

// Manual is one formal manual as A14 dummy input.
type Manual struct {
	FormalManual
	Name string // the manual ID
	// Distance is the scenario distance: the start of the manual's distance
	// band (04 §9.1: 御风保持 5–8 米), 0 without one.
	Distance num.Millimetres
	// DummyInterval is the A14 dummy's swing interval: DummySwing for a
	// manual with take-hit mechanics (血煞反击), else 0 (it never swings).
	DummyInterval num.Millis
}

// DummySwing is the swing interval of the A14 dummy for take-hit
// mechanics (one hit per second, P0-A14).
const DummySwing num.Millis = 1000

func loadFormal(t testing.TB, dir string) FormalFile {
	t.Helper()
	var f FormalFile
	readJSON(t, filepath.Join(dir, FormalFileName), &f)
	return f
}

// Manuals returns the manuals of dir/formal_manuals.json keyed by manual
// ID (e.g. "bcd_du").
func Manuals(t testing.TB, dir string) map[build.ManualID]Manual {
	t.Helper()
	f := loadFormal(t, dir)
	out := map[build.ManualID]Manual{}
	for _, m := range f.Manuals {
		out[m.Manual] = NewManual(m)
	}
	if len(out) != 8 {
		t.Fatalf("%s: %d manuals", FormalFileName, len(out))
	}
	return out
}

// NewManual derives the A14 dummy setup of a formal manual.
func NewManual(m FormalManual) Manual {
	out := Manual{FormalManual: m, Name: string(m.Manual)}
	if len(m.Mechanics.Distance) > 0 {
		out.Distance = m.Mechanics.Distance[0].Min
	}
	for _, r := range m.Mechanics.Resources {
		for _, g := range r.Gains {
			if len(g.OnTakeHitAfter) > 0 {
				out.DummyInterval = DummySwing
			}
		}
	}
	return out
}

// WithStatuses returns base plus the rows of extra whose ID base lacks.
func WithStatuses(base, extra []combat.StatusDef) []combat.StatusDef {
	out := slices.Clone(base)
	for _, s := range extra {
		if !slices.ContainsFunc(out, func(b combat.StatusDef) bool { return b.ID == s.ID }) {
			out = append(out, s)
		}
	}
	return out
}
