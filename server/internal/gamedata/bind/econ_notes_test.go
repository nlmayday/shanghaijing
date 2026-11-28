package bind

import "testing"

// DEC-2026-085: every budget account of ECO-REWARD-LEDGER-V1 is listed for
// the ledger report, BUD-ACHIEVE with 0/0 caps drawing on BUD-SOCIAL,
// BUD-COMP outside the natural budget, and no equipment cap anywhere.
func TestBudgetNotes(t *testing.T) {
	notes, err := BudgetNotes(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]BudgetNote{}
	for _, n := range notes {
		by[n.ID] = n
		if n.EquipmentCapSet {
			t.Errorf("%s: equipment cap set", n.ID)
		}
	}
	if len(notes) != 5 {
		t.Errorf("notes %+v, want quest, activity, social, achieve, comp", notes)
	}
	a := by["BUD-ACHIEVE"]
	if !a.Natural || !a.StoneCapSet || a.StoneCapR != 0 || !a.MaterialCapSet || a.MaterialCapMilli != 0 || a.ResourceBudget != "BUD-SOCIAL" {
		t.Errorf("achieve %+v", a)
	}
	c := by["BUD-COMP"]
	if c.Natural || c.StoneCapSet || c.MaterialCapSet {
		t.Errorf("comp %+v", c)
	}
	if q := by["BUD-QUEST/CULT-QUEST"]; !q.Natural || q.StoneCapR != 56 {
		t.Errorf("quest %+v", q)
	}
}
