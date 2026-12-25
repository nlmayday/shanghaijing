package formal

import "testing"

// P2-S07e (ISS-333⑥ and the kill-count ruling, 总指挥 2026-12-25): every
// chapter-1 quest carries the node of 25 §3 as its required node, and the
// kill objectives count six normal monsters (MQ103, m102) and one elite
// (MQ105, m104).
func TestP2S07eChapterOneGatesAndKillCounts(t *testing.T) {
	quests, objectives, _, _ := p2d07Rows(t)
	for _, want := range p2d07Chapter {
		q, ok := quests[want.id]
		if !ok {
			t.Errorf("%s not configured", want.id)
			continue
		}
		if n, _ := q["required_node"].(int64); n != want.node {
			t.Errorf("%s required_node %v, want %d (25 §3)", want.id, q["required_node"], want.node)
		}
	}
	for id, count := range map[string]int64{"obj_mq103_kill": 6, "obj_mq105_kill": 1} {
		if n, _ := objectives[id]["count"].(int64); n != count {
			t.Errorf("%s count %v, want %d", id, objectives[id]["count"], count)
		}
	}
}
