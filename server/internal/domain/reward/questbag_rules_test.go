package reward_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
)

// P2-B05 / 15 §5: a bundle grant goes to the quest container when its
// template is configured container QUEST or the grant says delivery
// QUEST_CONTAINER; any other grant goes to the ordinary bag. A quest
// template stays in the quest container even if the grant says DIRECT.
func TestBundleGrantContainer(t *testing.T) {
	const quest, potion = "item_xinglu_jade", "item_hp_potion_t1"
	rows := []map[string]any{
		bundleRowT(t, "rb_qdirect", quest, "DIRECT"),
		bundleRowT(t, "rb_qdeliv", potion, "QUEST_CONTAINER"),
		bundleRowT(t, "rb_plain", potion, "DIRECT"),
	}
	r, err := bindRules(t, rows)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"rb_qdirect": reward.ContainerQuestBag,
		"rb_qdeliv": reward.ContainerQuestBag, "rb_plain": reward.ContainerBag} {
		b, ok := r.Bundle(id)
		if !ok || len(b.Items) != 1 || b.Items[0].Container != want {
			t.Errorf("%s: %+v, want container %s", id, b.Items, want)
		}
	}
}

func bundleRowT(t *testing.T, id, item, delivery string) map[string]any {
	t.Helper()
	return bundleRow(t, id, "QR-L", map[string]any{"item_grants": []any{map[string]any{
		"item_id": item, "amount": int64(1), "binding": "CHARACTER", "delivery": delivery}}})
}
