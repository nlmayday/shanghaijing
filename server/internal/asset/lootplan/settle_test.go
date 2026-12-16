package lootplan

import "testing"

// A credit is capped when the grant was more than what arrived (P2-B09c);
// the result finds a recipient's credit by character.
func TestCultivationCredit(t *testing.T) {
	for _, c := range []struct {
		credit CultivationCredit
		capped bool
	}{
		{CultivationCredit{CharacterID: 1, Amount: 10, Offered: 10}, false},
		{CultivationCredit{CharacterID: 1, Amount: 4, Offered: 10}, true},
		{CultivationCredit{CharacterID: 1, Amount: 0, Offered: 10}, true},
	} {
		if got := c.credit.Capped(); got != c.capped {
			t.Errorf("%+v Capped %v, want %v", c.credit, got, c.capped)
		}
	}
	r := SettleResult{Cultivation: []CultivationCredit{{CharacterID: 3, Amount: 5, Offered: 7},
		{CharacterID: 8, Amount: 0, Offered: 7}}}
	if got, ok := r.CultivationOf(8); !ok || got.Amount != 0 || got.Offered != 7 {
		t.Errorf("CultivationOf(8) = %+v %v", got, ok)
	}
	if got, ok := r.CultivationOf(3); !ok || got.Amount != 5 {
		t.Errorf("CultivationOf(3) = %+v %v", got, ok)
	}
	if _, ok := r.CultivationOf(4); ok {
		t.Error("CultivationOf(4) found a credit")
	}
}
