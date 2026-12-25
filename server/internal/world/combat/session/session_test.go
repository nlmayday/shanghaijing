package session_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

func formalRules(t *testing.T) session.Rules {
	t.Helper()
	data := filepath.Join("..", "..", "..", "..", "..", "data")
	reg, err := schema.Load(filepath.Join(data, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Unix(1_800_000_000, 0))}).Load(filepath.Join(data, "config"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := session.RulesFrom(snap)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The windows come from combat_rules.out_of_combat_ms (DEC-2026-054):
// 5 s, 10 s once a player took part.
func TestRulesFromConfig(t *testing.T) {
	r := formalRules(t)
	if r.PVE != 5000 || r.PVP != 10000 {
		t.Fatalf("rules %+v, want 5000 / 10000", r)
	}
	if err := (session.Rules{PVE: 0, PVP: 1}).Validate(); !errors.Is(err, session.ErrInvalidRules) {
		t.Fatalf("zero window accepted: %v", err)
	}
}

// 05 §2.2: a qualifying event starts combat; every further event extends
// it; 5 s with none ends it (the end instant is outside, half open).
func TestCombatStatePVE(t *testing.T) {
	r := session.Rules{PVE: 5000, PVP: 10000}
	var st entity.CombatState
	if r.In(&st, 0) {
		t.Fatal("in combat before any event")
	}
	if !r.Engage(&st, 1000, false, 7) || !r.In(&st, 1000) || st.Session != 7 {
		t.Fatalf("first event did not start session 7: %+v", st)
	}
	if r.Engage(&st, 3000, false, 8) || st.Session != 7 {
		t.Fatalf("second event started a new session: %+v", st)
	}
	if _, ended := r.Expire(&st, 7999); ended || !r.In(&st, 7999) {
		t.Fatal("left combat before 5 s without events")
	}
	if r.In(&st, 8000) {
		t.Fatal("still in combat at last event + 5 s")
	}
	end, ended := r.Expire(&st, 8050)
	if !ended || end.Session != 7 || end.Duration != 7000 || end.PVP {
		t.Fatalf("end %+v %v, want session 7 lasting 7000 ms", end, ended)
	}
	if st.Active || r.In(&st, 8050) {
		t.Fatal("state not cleared after the end")
	}
	if !r.Engage(&st, 9000, false, 9) || st.Since != 9000 {
		t.Fatalf("next event did not start a fresh session: %+v", st)
	}
}

// Engaging a player during the session lengthens the window to 10 s for
// the rest of it.
func TestCombatStatePVPWindow(t *testing.T) {
	r := session.Rules{PVE: 5000, PVP: 10000}
	var st entity.CombatState
	r.Engage(&st, 0, false, 1)
	r.Engage(&st, 1000, true, 1)
	if !r.In(&st, 10_999) || r.In(&st, 11_000) {
		t.Fatal("PVP window is not 10 s after the last event")
	}
	end, ok := r.Expire(&st, 11_000)
	if !ok || !end.PVP || end.Duration != 11_000 {
		t.Fatalf("end %+v", end)
	}
}

// P2-S07f: the resend threshold of the combat state event comes from
// combat_rules.out_of_combat_ms (placeholder 1000 ms, ISS-336); Engage keeps
// the absolute leave moment (Until), the PVP window included; a negative
// threshold is refused.
func TestResendThresholdAndUntil(t *testing.T) {
	r := formalRules(t)
	if r.Resend != 1000 {
		t.Fatalf("resend %d, want 1000", r.Resend)
	}
	if err := (session.Rules{PVE: 1, PVP: 1, Resend: -1}).Validate(); !errors.Is(err, session.ErrInvalidRules) {
		t.Fatalf("negative resend accepted: %v", err)
	}
	var st entity.CombatState
	r.Engage(&st, 1000, false, 1)
	if st.Until != 6000 {
		t.Fatalf("until %d, want 6000", st.Until)
	}
	r.Engage(&st, 2000, true, 1)
	if st.Until != 12000 {
		t.Fatalf("until %d after a PVP event, want 12000", st.Until)
	}
	r.Expire(&st, 12000)
	if st.Until != 0 {
		t.Fatalf("until %d after the end, want 0", st.Until)
	}
}
