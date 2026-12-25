package tutorial

import "github.com/nlmayday/shanghaijing/server/internal/persist/tutorialdb"

// HUDHighlights is the HUD highlight elements of step n (1-based) of flow
// f as the step update carries them.
func (rs Rules) HUDHighlights(f Flow, n int) []string {
	st := rs.view(f, tutorialdb.Row{State: tutorialdb.StateActive, Step: n}, nil)
	var out []string
	for _, h := range st.Update.GetStep().GetHighlights() {
		if e := h.GetHud().GetElement(); e != "" {
			out = append(out, e)
		}
	}
	return out
}
