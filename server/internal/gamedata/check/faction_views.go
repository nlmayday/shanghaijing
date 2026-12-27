package check

import (
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// ExtraFactionView (P2-B19): a faction-view screen
// (dialogue_refs.faction_views; 03_content/11 §7.2) carries exactly one
// line for every class of class/classes (a missing key may not be
// published, §7.1 末段) and one confirm option that does not affect the
// outcome (the screen sets no choice key; listening is a CHOICE objective
// on that option).
const ExtraFactionView = "CFG-X-FACTION-VIEW"

const dialoguesTable = "quest/dialogue_refs"

func factionViewBatch() []Check {
	return []Check{
		{ID: ExtraFactionView, Title: "门派视角屏：每个职业恰好一句、只有一个不影响结果的确认选项",
			Level: LevelBlocking, Domains: []string{"quest", "class"}, Run: checkFactionViews, Extra: true},
	}
}

func checkFactionViews(c *Context) []Finding {
	var classes []string
	for _, r := range c.rows("class/classes") {
		classes = append(classes, rowID(r))
	}
	var out []Finding
	for _, r := range c.rows(dialoguesTable) {
		views := list(r.Data, "faction_views")
		if views == nil {
			continue
		}
		out = append(out, factionClassFindings(r, views, classes)...)
		ch := list(r.Data, "choices")
		if len(ch) != 1 || affectsOutcome(ch[0]) {
			out = append(out, fail(ExtraFactionView, r, "/choices",
				"faction-view screen %s needs exactly one confirm option with affects_outcome false, has %d",
				rowID(r), len(ch)))
		}
	}
	return out
}

// factionClassFindings reports a class with no line and a class with two.
func factionClassFindings(r gamedata.Row, views []any, classes []string) []Finding {
	var out []Finding
	seen := map[string]bool{}
	for _, v := range views {
		m, _ := v.(map[string]any)
		cl := str(m, "class_id")
		if seen[cl] {
			out = append(out, fail(ExtraFactionView, r, "/faction_views",
				"faction-view screen %s lists class %s twice", rowID(r), cl))
		}
		seen[cl] = true
	}
	for _, cl := range classes {
		if !seen[cl] {
			out = append(out, fail(ExtraFactionView, r, "/faction_views",
				"faction-view screen %s: class %s is missing its line", rowID(r), cl))
		}
	}
	return out
}

func affectsOutcome(v any) bool {
	m, _ := v.(map[string]any)
	b, _ := m["affects_outcome"].(bool)
	return b
}
