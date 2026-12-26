package formal

import "testing"

// ISS-348 (controller 2026-12-26): the three E01-style heavy sector swings
// are 90 degrees wide, not 120, so a sidestep out of the cone is possible
// inside the 0.9 s windup. Radius and windup stay as they were.
func TestISS348HeavySectorsAre90Degrees(t *testing.T) {
	skills := byKey(t, table(t, "skill/skills"), "id")
	for _, id := range []string{"e01_m104", "e01_m204", "w01_fan_m108"} {
		row := skills[id]
		if row == nil {
			t.Fatalf("skill %s missing", id)
		}
		if str(row["shape"]) != "SECTOR" {
			t.Errorf("%s: shape %v, want SECTOR", id, row["shape"])
		}
		if got := ival(t, row["angle"]); got != 90 {
			t.Errorf("%s: angle %d, want 90", id, got)
		}
		if got := ival(t, row["windup_ms"]); got != 900 {
			t.Errorf("%s: windup_ms %d, want 900 (unchanged)", id, got)
		}
		if got := ival(t, row["radius"]); got != 4 {
			t.Errorf("%s: radius %d, want 4 (unchanged)", id, got)
		}
	}
}
