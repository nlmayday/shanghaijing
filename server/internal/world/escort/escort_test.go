package escort

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// P2-A18 escort logic (02_requirements/14 §5 护送行): test values, not
// formal data.

func row() map[string]any {
	return map[string]any{"id": "esc_a", "escort_id": "esc_a", "map_id": "m1", "npc_id": "npc_a",
		"checkpoint_marker_ids": []any{"cp_1", "cp_2"}, "mechanic_event_id": "mech_a",
		"move_speed_mm_s": int64(4000), "escort_radius_m": 10.0, "start_radius_m": 3.0,
		"wait_after_ms": int64(1000), "abandon_after_ms": int64(5000), "stuck_window_ms": int64(2000),
		"stuck_min_move_m": 0.5}
}

func TestSetFromParsesRows(t *testing.T) {
	s, err := SetFrom([]map[string]any{row()})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := s.ForNPC("m1", "npc_a")
	if !ok || d.ID != "esc_a" || d.Mechanic != "mech_a" || len(d.Checkpoints) != 2 || d.Speed != 4000 ||
		d.Radius != 10_000 || d.StartRadius != 3_000 || d.WaitAfter != 1000 || d.AbandonAfter != 5000 ||
		d.StuckWindow != 2000 || d.StuckMin != 500 {
		t.Fatalf("def %+v %v", d, ok)
	}
	if _, ok := s.ForNPC("m2", "npc_a"); ok {
		t.Fatal("escort found on another map")
	}
	if got := s.ForMap("m1"); len(got) != 1 {
		t.Fatalf("ForMap %+v", got)
	}
}

func TestSetFromRejectsBadRows(t *testing.T) {
	cases := map[string]func(map[string]any){
		"no checkpoints":      func(r map[string]any) { r["checkpoint_marker_ids"] = []any{} },
		"repeated checkpoint": func(r map[string]any) { r["checkpoint_marker_ids"] = []any{"cp_1", "cp_1"} },
		"no speed":            func(r map[string]any) { r["move_speed_mm_s"] = int64(0) },
		"abandon before wait": func(r map[string]any) { r["abandon_after_ms"] = int64(500) },
		"no stuck window":     func(r map[string]any) { r["stuck_window_ms"] = int64(0) },
		"no mechanic":         func(r map[string]any) { delete(r, "mechanic_event_id") },
	}
	for name, mutate := range cases {
		r := row()
		mutate(r)
		if _, err := SetFrom([]map[string]any{r}); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig", name, err)
		}
	}
	second := row()
	second["id"], second["escort_id"], second["mechanic_event_id"] = "esc_b", "esc_b", "mech_b"
	if _, err := SetFrom([]map[string]any{row(), second}); !errors.Is(err, ErrConfig) {
		t.Errorf("two escorts of one NPC: %v", err)
	}
	second["npc_id"], second["mechanic_event_id"] = "npc_b", "mech_a"
	if _, err := SetFrom([]map[string]any{row(), second}); !errors.Is(err, ErrConfig) {
		t.Errorf("two escorts sharing a mechanic event: %v", err)
	}
}

// ISS-365④: the loader gives a metre column with a fraction as a decimal
// literal (yamlx.Decimal), not float64; every metre column reads it to
// whole millimetres (stuck_min_move_m 0.5 → 500 mm).
func TestSetFromReadsDecimalMetres(t *testing.T) {
	r := row()
	r["escort_radius_m"], r["start_radius_m"], r["stuck_min_move_m"] =
		yamlx.Decimal("12.5"), yamlx.Decimal("3.25"), yamlx.Decimal("0.5")
	s, err := SetFrom([]map[string]any{r})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.ForNPC("m1", "npc_a")
	if d.Radius != 12_500 || d.StartRadius != 3_250 || d.StuckMin != 500 {
		t.Fatalf("radius %d, start %d, stuck %d mm", d.Radius, d.StartRadius, d.StuckMin)
	}
	r["stuck_min_move_m"] = yamlx.Decimal("0.0005") // more than three places: refused, not truncated
	if _, err := SetFrom([]map[string]any{r}); !errors.Is(err, ErrConfig) {
		t.Fatalf("four decimal places: %v", err)
	}
}

// The schema example as the loader parses it (stuck_min_move_m: 0.5,
// integer radii and times) is a usable escort set.
func TestSetFromParsesTheExampleFile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "data", "schema", "quest", "examples", "escorts.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	for _, x := range doc.(map[string]any)["rows"].([]any) {
		rows = append(rows, x.(map[string]any))
	}
	s, err := SetFrom(rows)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := s.ForNPC("w01", "npc_example_porter")
	if !ok || d.StuckMin != 500 || d.Radius != 10_000 || d.StartRadius != 3_000 || d.Speed != 2500 ||
		d.WaitAfter != 0 || d.AbandonAfter != 30_000 || d.StuckWindow != 4000 {
		t.Fatalf("porter escort %+v %v", d, ok)
	}
}

var (
	start = geom.Pt{X: 0, Y: 0}
	cp1   = geom.Pt{X: 10_000, Y: 0}
	cp2   = geom.Pt{X: 20_000, Y: 0}
)

func newRun(t *testing.T) *Run {
	t.Helper()
	s, err := SetFrom([]map[string]any{row()})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.ForNPC("m1", "npc_a")
	return NewRun(Route{Def: d, Points: []Point{{Center: cp1, Radius: 1000}, {Center: cp2, Radius: 1000}}}, start, 0)
}

func obs(now num.Millis, escort, escorter geom.Pt) Observation {
	return Observation{Now: now, Escort: escort, Escorter: escorter, Present: true}
}

func TestRunArrivesAtEachCheckpointOnceAndSucceedsAtTheLast(t *testing.T) {
	r := newRun(t)
	if r.Target() != cp1 || r.Back() != start {
		t.Fatalf("target %v back %v", r.Target(), r.Back())
	}
	if v := r.Step(obs(100, geom.Pt{X: 5000}, geom.Pt{X: 5000, Y: 2000})); v.Arrived || v.End != None {
		t.Fatalf("half way: %+v", v)
	}
	v := r.Step(obs(200, geom.Pt{X: 9500}, geom.Pt{X: 9000, Y: 2000}))
	if !v.Arrived || v.End != None || r.Reached != 1 || r.Target() != cp2 || r.Back() != cp1 {
		t.Fatalf("at cp1: %+v reached %d", v, r.Reached)
	}
	if v := r.Step(obs(300, geom.Pt{X: 9500}, geom.Pt{X: 9000, Y: 2000})); v.Arrived {
		t.Fatalf("cp1 again counted: %+v", v)
	}
	v = r.Step(obs(400, cp2, geom.Pt{X: 19_000, Y: 2000}))
	if !v.Arrived || v.End != Success || r.Reached != 2 {
		t.Fatalf("at the end: %+v reached %d", v, r.Reached)
	}
}

func TestRunWaitsOutsideTheRadiusAndResumes(t *testing.T) {
	r := newRun(t)
	far := geom.Pt{X: 0, Y: 30_000}
	if v := r.Step(obs(100, start, far)); v.Halt || r.Waiting {
		t.Fatalf("waits at once: %+v", v)
	}
	v := r.Step(obs(1100, start, far)) // out for 1000 ms = wait_after_ms
	if !v.Halt || !r.Waiting || v.End != None || r.AbandonAt() != 100+5000 {
		t.Fatalf("after wait_after_ms: %+v waiting %v", v, r.Waiting)
	}
	// Standing still while waiting is not being stuck.
	if v := r.Step(obs(4000, start, far)); v.Unstick || v.End != None {
		t.Fatalf("waiting: %+v", v)
	}
	v = r.Step(obs(4100, start, geom.Pt{X: 0, Y: 5000}))
	if r.Waiting || v.Halt || v.End != None || r.AbandonAt() != 0 {
		t.Fatalf("back in the radius: %+v waiting %v", v, r.Waiting)
	}
}

func TestRunAbandonedAfterTooLongAway(t *testing.T) {
	r := newRun(t)
	far := geom.Pt{X: 0, Y: 30_000}
	r.Step(obs(100, start, far))
	if v := r.Step(obs(5099, start, far)); v.End != None {
		t.Fatalf("ended early: %+v", v)
	}
	if v := r.Step(obs(5100, start, far)); v.End != Abandoned {
		t.Fatalf("away for abandon_after_ms: %+v", v)
	}
}

func TestRunEndsWhenTheEscorterIsGone(t *testing.T) {
	r := newRun(t)
	r.Step(obs(100, cp1, cp1)) // cp1 reached
	if v := r.Step(Observation{Now: 200, Escort: cp1}); v.End != LeftMap || r.Reached != 1 {
		t.Fatalf("escorter gone: %+v reached %d", v, r.Reached)
	}
	for _, why := range []End{Died, ObjectiveGone} {
		if v := r.Step(Observation{Now: 300, Escort: cp1, Why: why}); v.End != why {
			t.Fatalf("escorter %v: %+v", why, v)
		}
	}
}

func TestRunStuckReturnsToTheLastCheckpoint(t *testing.T) {
	r := newRun(t)
	near := geom.Pt{X: 0, Y: 2000}
	if v := r.Step(obs(1000, geom.Pt{X: 1000}, near)); v.Unstick {
		t.Fatalf("stuck before the window: %+v", v)
	}
	// Moved 300 mm in the 2000 ms window: below stuck_min_move_m.
	v := r.Step(obs(2000, geom.Pt{X: 300}, near))
	if !v.Unstick || v.End != None || r.Back() != start {
		t.Fatalf("stuck before cp1: %+v", v)
	}
	r.Step(obs(2100, cp1, cp1))
	if v := r.Step(obs(4100, geom.Pt{X: 10_300}, cp1)); !v.Unstick || r.Back() != cp1 || v.End != None {
		t.Fatalf("stuck after cp1: %+v back %v", v, r.Back())
	}
	// Moving enough is not stuck.
	r.Step(obs(4200, cp1, cp1))
	if v := r.Step(obs(6300, geom.Pt{X: 13_000}, geom.Pt{X: 13_000})); v.Unstick {
		t.Fatalf("moving counted as stuck: %+v", v)
	}
}

func TestRootIsPerCharacterEscortAndCheckpoint(t *testing.T) {
	if got := Root(9, "m1", "esc_a", 2); got != "escort:9:m1:esc_a:2" {
		t.Fatalf("root %q", got)
	}
}

// P2-A18b: a restart resumes after the checkpoints the book committed,
// never past the last leg.
func TestRunResumesAfterCommittedCheckpoints(t *testing.T) {
	r := newRun(t)
	if at := r.Resume(1, 0); at != cp1 || r.Reached != 1 || r.Target() != cp2 || r.Back() != cp1 {
		t.Fatalf("resume 1: at %v reached %d", at, r.Reached)
	}
	// Moving off cp1 within the stuck window is progress from cp1.
	if v := r.Step(obs(2000, geom.Pt{X: 15_000}, geom.Pt{X: 15_000})); v.Unstick || v.Arrived {
		t.Fatalf("after resume: %+v", v)
	}
	r = newRun(t)
	if at := r.Resume(5, 0); at != cp1 || r.Reached != 1 {
		t.Fatalf("resume past the last leg: at %v reached %d", at, r.Reached)
	}
	r = newRun(t)
	if at := r.Resume(0, 0); at != start || r.Reached != 0 {
		t.Fatalf("resume 0: at %v reached %d", at, r.Reached)
	}
}
