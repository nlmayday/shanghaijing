package quest_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
)

// P2-B21: binding freezes an objective's prerequisites into its spec and
// refuses prerequisites outside the quest, on the objective itself or in a
// cycle (the data check CFG-X-OBJ-PREREQ says the same before release).

func setPrereqs(s source, objective string, prereqs ...string) {
	for _, r := range s[quest.ObjectivesTable] {
		if r["id"] == objective {
			r["prerequisite_objective_ids"] = anys(prereqs...)
		}
	}
}

func TestBindRulesFreezesObjectivePrerequisites(t *testing.T) {
	q, _ := bindTest(t, seqConfig()).Quest("q_seq")
	if !slices.Equal(q.Objectives[2].Spec.Prereqs, []string{"o_a", "o_b"}) || len(q.Objectives[0].Spec.Prereqs) != 0 {
		t.Fatalf("specs %+v", q.Objectives)
	}
}

func TestBindRulesRejectsBadObjectivePrerequisites(t *testing.T) {
	cases := map[string]struct {
		set  func(source)
		want string
	}{
		"other quest": {func(s source) { setPrereqs(s, "o_y", "o_a") }, "not an objective of"},
		"itself":      {func(s source) { setPrereqs(s, "o_x", "o_x") }, "itself"},
		"cycle":       {func(s source) { setPrereqs(s, "o_x", "o_y") }, "cycle"},
	}
	for name, c := range cases {
		s := seqConfig()
		c.set(s)
		_, err := quest.BindRules(s)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want %q", name, err, c.want)
		}
	}
}
