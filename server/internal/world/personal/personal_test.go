package personal

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// P2-A20 personal quest units (03_content/08 §2 SQ105, SQ106): test values,
// not formal data. Metre columns come as the loader gives them: int64 or a
// decimal literal.

func row() map[string]any {
	return map[string]any{"id": "pu_a", "unit_id": "pu_a", "map_id": "m1", "monster_id": "m_weak",
		"trigger_marker_id": "ev_a", "trigger_radius_m": int64(6), "leave_radius_m": yamlx.Decimal("15.5"),
		"objective_event_type": "KILL", "objective_ref": "m_weak"}
}

func TestSetFromParsesRows(t *testing.T) {
	obs := row()
	obs["id"], obs["unit_id"], obs["objective_event_type"], obs["objective_ref"] = "pu_b", "pu_b", "MECHANIC", "mech_watch"
	s, err := SetFrom([]map[string]any{row(), obs})
	if err != nil {
		t.Fatal(err)
	}
	got := s.ForMap("m1")
	if len(got) != 2 {
		t.Fatalf("ForMap %+v", got)
	}
	d := got[0]
	if d.ID != "pu_a" || d.Map != "m1" || d.Monster != "m_weak" || d.Trigger != "ev_a" || d.TriggerRadius != 6_000 ||
		d.LeaveRadius != 15_500 || d.Kind != KindKill || d.Ref != "m_weak" {
		t.Fatalf("def %+v", d)
	}
	if got[1].Kind != KindMechanic || got[1].Ref != "mech_watch" {
		t.Fatalf("observation def %+v", got[1])
	}
	if len(s.ForMap("m2")) != 0 {
		t.Fatal("units found on another map")
	}
	var none *Set
	if none.ForMap("m1") != nil {
		t.Fatal("nil set has units")
	}
}

func TestSetFromRejectsBadRows(t *testing.T) {
	cases := map[string]func(map[string]any){
		"no monster":          func(r map[string]any) { delete(r, "monster_id") },
		"no trigger":          func(r map[string]any) { delete(r, "trigger_marker_id") },
		"no trigger radius":   func(r map[string]any) { r["trigger_radius_m"] = 0.0 },
		"leave inside circle": func(r map[string]any) { r["leave_radius_m"] = 5.0 },
		"unknown event type":  func(r map[string]any) { r["objective_event_type"] = "COLLECT" },
		"kill of another":     func(r map[string]any) { r["objective_ref"] = "m106" },
		"no objective ref":    func(r map[string]any) { delete(r, "objective_ref") },
	}
	for name, mutate := range cases {
		r := row()
		mutate(r)
		if _, err := SetFrom([]map[string]any{r}); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig", name, err)
		}
	}
	if _, err := SetFrom([]map[string]any{row(), row()}); !errors.Is(err, ErrConfig) {
		t.Errorf("repeated unit_id: %v", err)
	}
}

func TestPersonalTemplateTag(t *testing.T) {
	if !Tagged(map[string]any{"tags": []any{"p2_fill", Tag}}) || Tagged(map[string]any{"tags": []any{"p2_fill"}}) ||
		Tagged(map[string]any{}) {
		t.Fatal("quest_personal tag not read")
	}
}
