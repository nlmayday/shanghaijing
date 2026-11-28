package build

import "testing"

// DEC-2026-059: machine codes for source_type, soul source category and
// soul slot.
func TestMachineCodes(t *testing.T) {
	cases := []struct {
		got  []string
		want []string
	}{
		{codes(AllSourceTypes()), []string{"DROP", "CRAFT", "FUSE", "QUEST", "SHOP", "ACTIVITY", "COMPENSATION", "MIGRATION", "TEST"}},
		{codes(AllSoulCategories()), []string{"NATAL", "WILD", "GUILD", "RANGER", "FUSED"}},
		{codes(AllSoulSlots()), []string{"NATAL", "BUILD"}},
	}
	for _, c := range cases {
		if len(c.got) != len(c.want) {
			t.Fatalf("got %v, want %v", c.got, c.want)
		}
		for i := range c.want {
			if c.got[i] != c.want[i] {
				t.Fatalf("got %v, want %v", c.got, c.want)
			}
		}
	}
	s := SoulInstance{SourceCategory: SoulCategoryWild, EquippedSlot: string(SoulSlotBuild)}
	if s.SourceCategory != "WILD" || s.EquippedSlot != "BUILD" {
		t.Fatal("soul instance fields not typed")
	}
}

func codes[T ~string](xs []T) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = string(x)
	}
	return out
}
