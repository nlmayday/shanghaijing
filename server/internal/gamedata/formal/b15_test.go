package formal

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
)

// P2-B15 (QUEST-B02, MQ106 part; 02_requirements/14 §8.1): with the formal
// configuration the quest domain binds MQ106 as the personal investigation
// standing in for the fox-king event — its three INTERACT objectives alone
// complete it (no event objective is required, so it completes with no
// public event running) — and the binding itself refuses an alternative
// whose reward bundle carries a rare asset, so the bound MQ106 reward has
// none of the event's rare pool.
func TestB15MQ106CompletesByThePersonalInvestigation(t *testing.T) {
	qr, err := quest.BindRules(snap(t))
	if err != nil {
		t.Fatalf("quest domain does not bind: %v", err)
	}
	q, ok := qr.Quest("mq106")
	if !ok {
		t.Fatal("mq106 not bound")
	}
	if q.AlternativeFor != "EVT_QH_FOX_KING" {
		t.Fatalf("mq106 alternative for %q, want EVT_QH_FOX_KING", q.AlternativeFor)
	}
	if len(q.Objectives) != 3 {
		t.Fatalf("mq106 has %d objectives, want the three investigation points", len(q.Objectives))
	}
	for _, o := range q.Objectives {
		if o.EventType != quest.TypeInteract || o.AlternativeFor != q.AlternativeFor || o.Spec.MarkerID == "" {
			t.Errorf("mq106 objective %s: %+v, want an INTERACT alternative with a marker", o.ID, o)
		}
	}
	for _, id := range qr.QuestIDs() {
		if id == "mq106" {
			continue
		}
		if other, _ := qr.Quest(id); other.AlternativeFor != "" {
			t.Errorf("%s is bound as an alternative of %s", id, other.AlternativeFor)
		}
	}
}
