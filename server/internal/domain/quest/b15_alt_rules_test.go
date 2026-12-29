package quest_test

import (
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
)

// P2-B15: the personal-investigation alternative (02_requirements/14 §8.1,
// QUEST-B02 MQ106): objectives.alternative_for names the world event the
// objectives stand in for. The quest completes through them alone; its
// reward bundle carries no rare asset (the event's rare pool is not the
// alternative's), and a quest mixing event and alternative objectives is
// the either-or group this phase does not implement (ISS-333④).

const altEvent = "EVT_TEST_KING"

// altConfig is testConfig with q_alt: two INTERACT objectives that are the
// personal investigation of altEvent, rewarded by rb_alt (no rare asset).
func altConfig() source {
	s := testConfig()
	s[quest.QuestsTable] = append(s[quest.QuestsTable],
		with(questRow("q_alt", "MAIN", nil, "o_alt_1", "o_alt_2"), map[string]any{"accept_npc_id": "npc_lu",
			"submit_npc_id": "npc_lu", "reward_bundle_id": "rb_alt"}))
	s[quest.ObjectivesTable] = append(s[quest.ObjectivesTable],
		objRow("o_alt_1", "INTERACT", 1, 1, map[string]any{"map_id": "w01", "interact_marker_id": "m_alt_1",
			"alternative_for": altEvent}),
		objRow("o_alt_2", "INTERACT", 1, 2, map[string]any{"map_id": "w01", "interact_marker_id": "m_alt_2",
			"alternative_for": altEvent}))
	s[quest.BundlesTable] = append(s[quest.BundlesTable],
		map[string]any{"id": "rb_alt", "content_version": int64(1), "rare_asset_count": int64(0)})
	return s
}

func TestBindRulesReadsTheAlternativeObjectives(t *testing.T) {
	r := bindTest(t, altConfig())
	q, _ := r.Quest("q_alt")
	if q.AlternativeFor != altEvent {
		t.Fatalf("q_alt alternative for %q, want %q", q.AlternativeFor, altEvent)
	}
	for _, o := range q.Objectives {
		if o.AlternativeFor != altEvent {
			t.Fatalf("objective %s alternative for %q", o.ID, o.AlternativeFor)
		}
	}
	if k, _ := r.Quest("q_kill"); k.AlternativeFor != "" || k.Objectives[0].AlternativeFor != "" {
		t.Fatalf("q_kill marked as an alternative: %+v", k)
	}
}

func TestBindRulesRefusesAnAlternativeWithRareRewardsOrMixedObjectives(t *testing.T) {
	cases := map[string]struct {
		set  func(source)
		want string
	}{
		"rare reward": {func(s source) {
			s[quest.BundlesTable][len(s[quest.BundlesTable])-1]["rare_asset_count"] = int64(1)
		}, "rare"},
		"mixed objectives": {func(s source) {
			s[quest.ObjectivesTable][len(s[quest.ObjectivesTable])-1]["alternative_for"] = nil
		}, "ISS-333"},
		"two events": {func(s source) {
			s[quest.ObjectivesTable][len(s[quest.ObjectivesTable])-1]["alternative_for"] = "EVT_OTHER"
		}, "EVT_OTHER"},
		"missing rare count": {func(s source) {
			delete(s[quest.BundlesTable][len(s[quest.BundlesTable])-1], "rare_asset_count")
		}, "rare"},
	}
	for name, c := range cases {
		s := altConfig()
		c.set(s)
		_, err := quest.BindRules(s)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want one naming %q", name, err, c.want)
		}
	}
}
