package observe

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// P2-A21 hold-to-observe (03_content/08 §2 SQ105 观察交互并坚持 15 秒):
// test values, not formal data. Metre columns come as the loader gives
// them: int64 or a decimal literal.

func row() map[string]any {
	return map[string]any{"id": "obs_a", "observation_id": "obs_a", "mechanic_event_id": "mech_watch",
		"monster_ids": []any{"m_echo", "m106"}, "duration_ms": int64(15_000), "range_m": yamlx.Decimal("8.5")}
}

func TestSetFromParsesRows(t *testing.T) {
	other := row()
	other["id"], other["observation_id"], other["mechanic_event_id"], other["monster_ids"] = "obs_b", "obs_b", "mech_b",
		[]any{"m106"}
	other["range_m"] = int64(3)
	s, err := SetFrom([]map[string]any{row(), other})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := s.For("m_echo", func(m string) bool { return m == "mech_watch" })
	if !ok || d.ID != "obs_a" || d.Mechanic != "mech_watch" || d.Duration != 15_000 || d.Range != 8_500 ||
		len(d.Monsters) != 2 {
		t.Fatalf("For(m_echo) %+v %v", d, ok)
	}
	if _, ok := s.For("m_echo", func(string) bool { return false }); ok {
		t.Fatal("an observation nobody waits for was found")
	}
	// m106 is in both rows: the first whose mechanic the player waits for.
	if d, ok := s.For("m106", func(m string) bool { return m == "mech_b" }); !ok || d.ID != "obs_b" || d.Range != 3_000 {
		t.Fatalf("For(m106, mech_b) %+v %v", d, ok)
	}
	if d, ok := s.For("m106", func(string) bool { return true }); !ok || d.ID != "obs_a" {
		t.Fatalf("For(m106, any) %+v %v", d, ok)
	}
	if _, ok := s.For("m101", func(string) bool { return true }); ok {
		t.Fatal("an unconfigured template is an observation target")
	}
	if got := s.Monsters(); len(got) != 2 {
		t.Fatalf("Monsters %v", got)
	}
	var none *Set
	if _, ok := none.For("m106", func(string) bool { return true }); ok {
		t.Fatal("nil set found a target")
	}
}

func TestSetFromRejectsBadRows(t *testing.T) {
	cases := map[string]func(map[string]any){
		"no mechanic":      func(r map[string]any) { delete(r, "mechanic_event_id") },
		"no monsters":      func(r map[string]any) { r["monster_ids"] = []any{} },
		"zero duration":    func(r map[string]any) { r["duration_ms"] = int64(0) },
		"zero range":       func(r map[string]any) { r["range_m"] = int64(0) },
		"four decimals":    func(r map[string]any) { r["range_m"] = yamlx.Decimal("1.2345") },
		"no observation":   func(r map[string]any) { delete(r, "observation_id"); delete(r, "id") },
		"duplicate target": func(r map[string]any) { r["monster_ids"] = []any{"m106", "m106"} },
	}
	for name, mut := range cases {
		t.Run(name, func(t *testing.T) {
			r := row()
			mut(r)
			if _, err := SetFrom([]map[string]any{r}); !errors.Is(err, ErrConfig) {
				t.Fatalf("err %v", err)
			}
		})
	}
	t.Run("twice", func(t *testing.T) {
		if _, err := SetFrom([]map[string]any{row(), row()}); !errors.Is(err, ErrConfig) {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("shared mechanic", func(t *testing.T) {
		b := row()
		b["id"], b["observation_id"] = "obs_b", "obs_b"
		if _, err := SetFrom([]map[string]any{row(), b}); !errors.Is(err, ErrConfig) {
			t.Fatalf("err %v", err)
		}
	})
}
