package igroup

import (
	"errors"
	"slices"
	"testing"
)

// P2-A19: ordered interaction groups. A group is a configured, ordered
// list of interaction markers on one map; doing them in order completes
// the group (its mechanic event), a wrong one resets the steps done
// (RESET) or is refused (REFUSE). The fixture rows are test values only.

func row(id, mapID, mech, wrong string, markers ...string) map[string]any {
	ms := make([]any, len(markers))
	for i, m := range markers {
		ms[i] = m
	}
	return map[string]any{"id": id, "group_id": id, "map_id": mapID, "marker_ids": ms, "mechanic_event_id": mech,
		"wrong_order": wrong}
}

func lamps(t *testing.T, wrong string) Group {
	t.Helper()
	s, err := SetFrom([]map[string]any{row("grp_lamps", "m1", "mech_lamps", wrong, "a", "b", "c")})
	if err != nil {
		t.Fatal(err)
	}
	g, ok := s.Of("m1", "b")
	if !ok {
		t.Fatal("marker b has no group")
	}
	return g
}

func TestRightOrderCompletes(t *testing.T) {
	g := lamps(t, "RESET")
	var p Progress
	want := []Outcome{Advanced, Advanced, Completed}
	for i, m := range []string{"a", "b", "c"} {
		var got Outcome
		p, got = g.Step(p, m)
		if got != want[i] {
			t.Fatalf("step %s: %v, want %v", m, got, want[i])
		}
	}
	if !p.Complete || !slices.Equal(g.Done(p), []string{"a", "b", "c"}) {
		t.Fatalf("progress %+v done %v", p, g.Done(p))
	}
}

func TestWrongOrderResetsEverythingDone(t *testing.T) {
	g := lamps(t, "RESET")
	p, _ := g.Step(Progress{}, "a")
	p, got := g.Step(p, "c")
	if got != Reset || p != (Progress{}) || len(g.Done(p)) != 0 {
		t.Fatalf("wrong step: %v %+v", got, p)
	}
	// A first step out of order resets too (nothing was done).
	if p, got = g.Step(Progress{}, "b"); got != Reset || p != (Progress{}) {
		t.Fatalf("wrong first step: %v %+v", got, p)
	}
	// The retry in the right order still completes.
	for _, m := range []string{"a", "b", "c"} {
		p, got = g.Step(p, m)
	}
	if got != Completed || !p.Complete {
		t.Fatalf("retry: %v %+v", got, p)
	}
}

func TestRefuseModeKeepsProgress(t *testing.T) {
	g := lamps(t, "REFUSE")
	p, _ := g.Step(Progress{}, "a")
	q, got := g.Step(p, "c")
	if got != Refused || q != p {
		t.Fatalf("refused step: %v %+v, want progress %+v kept", got, q, p)
	}
	if q, got = g.Step(q, "b"); got != Advanced || q.Next != 2 {
		t.Fatalf("next step: %v %+v", got, q)
	}
}

// Repeating a step already done changes nothing (a replayed request); a
// completed group answers AlreadyComplete to any of its markers.
func TestRepeatAndAlreadyComplete(t *testing.T) {
	g := lamps(t, "RESET")
	p, _ := g.Step(Progress{}, "a")
	p, _ = g.Step(p, "b")
	q, got := g.Step(p, "a")
	if got != Repeat || q != p {
		t.Fatalf("repeat a: %v %+v", got, q)
	}
	if q, got = g.Step(p, "b"); got != Repeat || q != p {
		t.Fatalf("repeat b: %v %+v", got, q)
	}
	p, _ = g.Step(p, "c")
	for _, m := range []string{"a", "c"} {
		if q, got = g.Step(p, m); got != AlreadyComplete || q != p {
			t.Fatalf("after completion %s: %v %+v", m, got, q)
		}
	}
}

func TestSetFromIndexesByMapAndMarker(t *testing.T) {
	s, err := SetFrom([]map[string]any{
		row("grp_lamps", "m1", "mech_lamps", "RESET", "a", "b", "c"),
		row("grp_mirrors", "m2", "mech_mirrors", "RESET", "a", "x"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if g, ok := s.Of("m2", "a"); !ok || g.ID != "grp_mirrors" || g.Mechanic != "mech_mirrors" || g.Map != "m2" ||
		g.WrongOrder != WrongReset || !slices.Equal(g.Markers, []string{"a", "x"}) {
		t.Fatalf("m2/a: %+v %v", g, ok)
	}
	if _, ok := s.Of("m1", "x"); ok {
		t.Fatal("x is not a marker of m1's group")
	}
	if got := s.ForMap("m1"); len(got) != 1 || got[0].ID != "grp_lamps" {
		t.Fatalf("ForMap(m1) %+v", got)
	}
	var nilSet *Set
	if _, ok := nilSet.Of("m1", "a"); ok || nilSet.ForMap("m1") != nil {
		t.Fatal("nil set has groups")
	}
}

func TestSetFromRejectsUnusableRows(t *testing.T) {
	for name, rows := range map[string][]map[string]any{
		"one marker":         {row("g", "m1", "mech", "RESET", "a")},
		"repeated marker":    {row("g", "m1", "mech", "RESET", "a", "b", "a")},
		"no mechanic":        {row("g", "m1", "", "RESET", "a", "b")},
		"no map":             {row("g", "", "mech", "RESET", "a", "b")},
		"unknown wrong mode": {row("g", "m1", "mech", "IGNORE", "a", "b")},
		"marker in two groups": {row("g1", "m1", "mech1", "RESET", "a", "b"),
			row("g2", "m1", "mech2", "RESET", "b", "c")},
		"mechanic of two groups": {row("g1", "m1", "mech", "RESET", "a", "b"),
			row("g2", "m1", "mech", "RESET", "c", "d")},
	} {
		if _, err := SetFrom(rows); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig", name, err)
		}
	}
}
