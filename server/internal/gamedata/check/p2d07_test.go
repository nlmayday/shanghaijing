package check

import (
	"fmt"
	"testing"
)

// P2-D07: CFG-CHK-008 counts quests against the stage scope list. With
// a scope that lists quests, the 30/35 totals are reported as 尚无数据
// (never as passed); every listed quest must exist and be in the table,
// and a quest row the list does not name is a finding.

func scopedQuestsFixture(t *testing.T, n int) (*fixture, *Scope) {
	f := newFixture(t)
	ids := make([]string, n)
	f.gen("quest/quests", "q", n, func(i int, r map[string]any) {
		r["type"] = "MAIN"
		r["reward_bundle_id"] = fmt.Sprintf("qr%d", i)
		r["prerequisites"] = []any{}
		ids[i] = fmt.Sprintf("q%d", i)
	})
	return f, &Scope{Stage: "PX", Quests: ids}
}

func TestQuestCountsFollowStageScope(t *testing.T) {
	f, s := scopedQuestsFixture(t, 6)
	mustPass(t, runScope(f, s, "CFG-CHK-008"))
	// Without a scope the full 30 main quests are still required.
	mustFail(t, f.run("CFG-CHK-008"), "CFG-CHK-008", "main_quests", "6")
}

func TestQuestScopeNamesMissingQuest(t *testing.T) {
	f, s := scopedQuestsFixture(t, 6)
	s.Quests = append(s.Quests, "q_missing")
	mustFail(t, runScope(f, s, "CFG-CHK-008"), "CFG-CHK-008", "q_missing")
}

func TestQuestOutsideScopeRejected(t *testing.T) {
	f, s := scopedQuestsFixture(t, 6)
	s.Quests = s.Quests[:5]
	mustFail(t, runScope(f, s, "CFG-CHK-008"), "CFG-CHK-008", "q5", "stage scope")
}

func TestQuestScopeReportsNoData(t *testing.T) {
	f, s := scopedQuestsFixture(t, 6)
	reg, tg, sm := repo(t)
	snap, issues := f.build()
	rep := Default().Run(&Context{Snap: snap, Schemas: reg, Targets: tg, StateMachines: sm, Scope: s}, issues)
	l := line(rep, "CFG-CHK-008")
	if len(l.NoData) == 0 || l.Failed() {
		t.Fatalf("CFG-CHK-008 with a quest scope: %+v", l)
	}
}
