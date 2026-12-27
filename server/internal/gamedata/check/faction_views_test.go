package check

import "testing"

// P2-B19: a faction-view screen (dialogue_refs.faction_views,
// CFG-X-FACTION-VIEW) has one line for every class of class/classes, each
// class once, and one confirm option that does not affect the outcome
// (03_content/11 §7.1 末段: a missing key may not be published; §7.2: no
// choice key). Screens without faction views are not looked at.

var fixtureClasses = []string{"qmj", "zyw", "bcd", "wly"}

// factionFixture has the four classes and the example dialogues, the
// faction-view example screen included.
func factionFixture(t *testing.T) *fixture {
	f := newFixture(t).use("quest/dialogue_refs", "class/classes")
	base := f.row("class/classes", 0)
	rows := make([]map[string]any, 0, len(fixtureClasses))
	for _, c := range fixtureClasses {
		r := deep(base).(map[string]any)
		r["id"], r["class_id"] = c, c
		rows = append(rows, r)
	}
	f.setRows("class/classes", rows)
	return f
}

// factionRow is the example's faction-view screen.
func factionRow(f *fixture) map[string]any {
	for _, r := range f.rows("quest/dialogue_refs") {
		if _, ok := r["faction_views"]; ok {
			return r
		}
	}
	f.t.Fatal("no faction-view example screen in quest/dialogue_refs")
	return nil
}

func TestFactionViewExampleValidatesAndPasses(t *testing.T) {
	f := factionFixture(t)
	if _, issues := f.build(); len(issues) != 0 {
		t.Fatalf("schema issues: %v", issues)
	}
	mustPass(t, f.run(ExtraFactionView))
}

func TestFactionViewMissingClassRejected(t *testing.T) {
	for _, skip := range fixtureClasses {
		f := factionFixture(t)
		r := factionRow(f)
		var kept []any
		for _, v := range r["faction_views"].([]any) {
			if v.(map[string]any)["class_id"] != skip {
				kept = append(kept, v)
			}
		}
		r["faction_views"] = kept
		mustFail(t, f.run(ExtraFactionView), ExtraFactionView, rowIDOf(r), skip, "missing")
	}
}

func TestFactionViewClassTwiceRejected(t *testing.T) {
	f := factionFixture(t)
	r := factionRow(f)
	views := r["faction_views"].([]any)
	dup := deep(views[1]).(map[string]any)
	r["faction_views"] = append(views, dup)
	mustFail(t, f.run(ExtraFactionView), ExtraFactionView, rowIDOf(r), dup["class_id"].(string), "twice")
}

func TestFactionViewNeedsOneConfirmOption(t *testing.T) {
	f := factionFixture(t)
	r := factionRow(f)
	ch := r["choices"].([]any)
	extra := deep(ch[0]).(map[string]any)
	extra["option_id"] = "other"
	r["choices"] = append(ch, extra)
	mustFail(t, f.run(ExtraFactionView), ExtraFactionView, rowIDOf(r), "one confirm option")
	f = factionFixture(t)
	r = factionRow(f)
	r["choices"].([]any)[0].(map[string]any)["affects_outcome"] = true
	mustFail(t, f.run(ExtraFactionView), ExtraFactionView, rowIDOf(r), "one confirm option")
}

func rowIDOf(r map[string]any) string {
	s, _ := r["id"].(string)
	return s
}
