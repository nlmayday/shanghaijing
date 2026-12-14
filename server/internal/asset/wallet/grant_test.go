package wallet

import (
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-B11b: the currency line of a result's costs or grants (chat “花费灵石
// 10”): name_key is the currencies row's display_name_key, ref_id its
// currency_id, the amount positive, never bound; one line per entry.
func TestGrantsOfEntries(t *testing.T) {
	c, err := CurrenciesFromRows([]map[string]any{{"id": "spirit_stone", "scope": "CHARACTER",
		"display_name_key": "loc.eco.currency.spirit_stone", "currency_id": "SPIRIT_STONE"}})
	if err != nil {
		t.Fatal(err)
	}
	got := c.Grants([]Posted{{Entry: Entry{Currency: "spirit_stone", Direction: Debit, Amount: 10}},
		{Entry: Entry{Currency: "spirit_stone", Direction: Credit, Amount: 3}}})
	want := []*pb.RewardGrant{
		{NameKey: "loc.eco.currency.spirit_stone", RefId: "SPIRIT_STONE", Amount: 10},
		{NameKey: "loc.eco.currency.spirit_stone", RefId: "SPIRIT_STONE", Amount: 3},
	}
	if len(got) != len(want) {
		t.Fatalf("grants %v", got)
	}
	for i := range want {
		if !proto.Equal(got[i], want[i]) {
			t.Errorf("grant %d = %v, want %v", i, got[i], want[i])
		}
	}
	if g := c.Grants(nil); g != nil {
		t.Errorf("no entries gave %v", g)
	}
}
