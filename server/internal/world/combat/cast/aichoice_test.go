package cast

import "testing"

// aiChoiceOf reads ai_priority, ai_weight and the boss_phase.N tag, and
// rejects rows the AI cannot choose with (ISS-316; review follow-up): two
// phase tags, a weight below 1 or above the draw's bound.
func TestAIChoiceOf(t *testing.T) {
	ok := []struct {
		row  map[string]any
		want AIChoice
	}{
		{map[string]any{}, AIChoice{Weight: 1}},
		{map[string]any{"ai_priority": int64(2), "ai_weight": int64(5), "ai_tags": []any{"boss_phase.3"}},
			AIChoice{Priority: 2, Weight: 5, Phase: 3}},
	}
	for _, c := range ok {
		got, err := aiChoiceOf(c.row)
		if err != nil || got != c.want {
			t.Errorf("row %v: %+v (%v), want %+v", c.row, got, err, c.want)
		}
	}
	for _, row := range []map[string]any{
		{"ai_tags": []any{"boss_phase.1", "boss_phase.2"}},
		{"ai_tags": []any{"boss_phase.0"}},
		{"ai_weight": int64(0)},
		{"ai_weight": int64(maxAIWeight + 1)},
	} {
		if _, err := aiChoiceOf(row); err == nil {
			t.Errorf("row %v accepted", row)
		}
	}
}
