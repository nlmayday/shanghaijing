package loot

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
)

type kindStacks struct{ cat map[string]string }

func (kindStacks) StackLimit(string) (int64, bool) { return 999, true }
func (k kindStacks) Category(t string) (string, bool) {
	c, ok := k.cat[t]
	return c, ok
}
func (kindStacks) Icon(string) string    { return "" }
func (kindStacks) NameKey(string) string { return "" }

// P2-B05 / 15 §5: a pickup lands in the quest container exactly for quest
// item templates; every other template, an equipment template and an
// unknown template go to the ordinary bag.
func TestPickupContainerKind(t *testing.T) {
	h := pickupHandler{stacks: kindStacks{cat: map[string]string{
		"quest_x": "QUEST_ITEM", "mat_a": "MATERIAL", "potion": "CONSUMABLE", "eq_sword": "EQUIPMENT"}}}
	for tpl, want := range map[string]string{"quest_x": kindQuestBag, "mat_a": kindBag, "potion": kindBag,
		"eq_sword": kindBag, "unknown": kindBag} {
		if got := h.containerKind(instance.Item{TemplateID: tpl}); got != want {
			t.Errorf("%s -> %s, want %s", tpl, got, want)
		}
	}
	if protoKind(kindQuestBag) == protoKind(kindBag) {
		t.Error("quest and bag kinds map to the same container kind")
	}
}

// The free-slot search runs on the container chosen for the item and
// honours that container's own capacity: a full bag does not make the
// roomier quest container full, and a full quest container is full.
func TestLowestFreeSlotPerContainer(t *testing.T) {
	at := func(slots ...int) []instance.Item {
		var out []instance.Item
		for _, s := range slots {
			out = append(out, instance.Item{Place: instance.Place{Slot: s}})
		}
		return out
	}
	if _, ok := lowestFreeSlot(4, at(0, 1, 2, 3)); ok {
		t.Error("a full bag reports a free slot")
	}
	if s, ok := lowestFreeSlot(40, nil); !ok || s != 0 {
		t.Errorf("empty quest bag: slot %d ok=%v", s, ok)
	}
	if _, ok := lowestFreeSlot(2, at(0, 1)); ok {
		t.Error("a full quest bag reports a free slot")
	}
}
