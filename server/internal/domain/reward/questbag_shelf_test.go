package reward

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
)

func filled(kind string, capacity int) *shelf {
	var items []instance.Item
	for s := range capacity {
		items = append(items, instance.Item{ID: int64(s + 1), Kind: instance.KindStack, TemplateID: "filler", Amount: 1,
			Place: instance.Place{Slot: s}})
	}
	return newShelf(1, kind, capacity, items)
}

// P2-B05 / 15 §5: a reward's quest piece is planned on the quest shelf
// whatever the state of the ordinary bag shelf; a full bag neither takes
// it nor blocks it, and an ordinary piece never lands on the quest shelf.
func TestQuestPieceUsesQuestShelfOnly(t *testing.T) {
	bag, quest := filled(ContainerBag, 4), newShelf(2, ContainerQuestBag, 40, nil)
	shelves := map[string]*shelf{ContainerBag: bag, ContainerQuestBag: quest}

	qp := piece{template: "item_xinglu_jade", amount: 1, limit: 999, container: ContainerQuestBag, source: SourceQuest}
	if _, ok := shelves[qp.container].place(qp, 7); !ok {
		t.Fatal("quest piece refused with a full ordinary bag")
	}
	if len(bag.taken) != 4 || len(quest.taken) != 1 {
		t.Errorf("slots taken: bag %d (want 4), quest %d (want 1)", len(bag.taken), len(quest.taken))
	}
	op := piece{template: "item_hp_potion_t1", amount: 1, limit: 99, container: ContainerBag, source: SourceQuest}
	if _, ok := shelves[op.container].place(op, 7); ok {
		t.Error("ordinary piece placed in a full bag")
	}
	if len(quest.taken) != 1 {
		t.Errorf("ordinary piece touched the quest shelf: %d slots taken", len(quest.taken))
	}
}

// The quest shelf has its own capacity: a quest piece that does not fit
// there is not placed (the reward then goes to the stash) even with an
// empty ordinary bag.
func TestQuestShelfCapacityIsItsOwn(t *testing.T) {
	bag, quest := newShelf(1, ContainerBag, 4, nil), filled(ContainerQuestBag, 2)
	qp := piece{template: "item_xinglu_jade", amount: 1, limit: 999, container: ContainerQuestBag, source: SourceQuest}
	if _, ok := quest.place(qp, 7); ok {
		t.Error("quest piece placed in a full quest shelf")
	}
	if len(bag.taken) != 0 {
		t.Error("ordinary bag shelf was used")
	}
}
