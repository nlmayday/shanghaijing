package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// landmarkScene has 8 landmarks and n players standing still, every other
// one inside a landmark's circle, each with a TRIGGERABLE quest on it in
// its loaded log (ISS-362): the landmark pass of every tick after the
// first look.
func landmarkScene(tb testing.TB, n int) *scene.Scene {
	tb.Helper()
	var ws []scene.Waystone
	for k := range 8 {
		ws = append(ws, scene.Waystone{ID: "lm_" + string(rune('a'+k)), Center: geom.Pt{X: int64(50_000 + 50_000*k), Y: 250_000},
			RadiusMM: 3000, Plain: true})
	}
	posted := 0
	sc := newScene(tb, flat{}, scene.Config{Waystones: ws, Discover: func(scene.DiscoverRequest) { posted++ },
		Quests: &scene.QuestConfig{Record: func(scene.QuestFact) { posted++ }}})
	for k := range n {
		w := ws[k%len(ws)]
		p := w.Center
		if k%2 == 1 {
			p.Y += 10_000 // outside
		}
		e := entity.Entity{Kind: entity.Player, Character: port.CharacterID(k + 1), Alive: true, Move: move.NewMover(p, 0, 0)}
		lw := []port.QuestWatch{{Kind: port.QuestVisitLandmark, Ref: w.ID}}
		e.Skills.Quests = port.QuestLog{Version: 1, Triggers: lw, Watches: lw}
		e.Skills.QuestsLoaded = true
		if _, err := sc.Entities().Add(e); err != nil {
			tb.Fatal(err)
		}
	}
	sc.Phase(zone.Tick{Seq: 1, At: 50}, zone.PhaseMovement) // the first look
	if posted != 0 {
		tb.Fatalf("standing players posted %d requests", posted)
	}
	return sc
}

// BenchmarkLandmarkPassStanding200 is the movement phase (landmark pass
// included) of one tick with 200 players standing in or near landmarks.
func BenchmarkLandmarkPassStanding200(b *testing.B) {
	sc := landmarkScene(b, 200)
	b.ReportAllocs()
	seq := uint64(1)
	for b.Loop() {
		seq++
		sc.Phase(zone.Tick{Seq: seq, At: num.Millis(seq * 50)}, zone.PhaseMovement)
	}
}

// Standing in a landmark allocates nothing and posts nothing (AGENTS.md §5
// hot path).
func TestLandmarkPassStandingAllocs(t *testing.T) {
	sc := landmarkScene(t, 50)
	seq := uint64(1)
	allocs := testing.AllocsPerRun(100, func() {
		seq++
		sc.Phase(zone.Tick{Seq: seq, At: num.Millis(seq * 50)}, zone.PhaseMovement)
	})
	if allocs != 0 {
		t.Fatalf("landmark pass: %.1f allocs", allocs)
	}
}
