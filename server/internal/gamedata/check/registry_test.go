package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

func TestCatalogIs26InOrder(t *testing.T) {
	if len(Catalog) != 26 {
		t.Fatalf("catalog has %d entries", len(Catalog))
	}
	for i, e := range Catalog {
		if want := fmt.Sprintf("CFG-CHK-%03d", i+1); e.ID != want || e.Title == "" || e.Level == "" {
			t.Fatalf("entry %d = %+v, want %s with title and level", i, e, want)
		}
	}
}

func TestReportHas26NumberedLinesAndExtras(t *testing.T) {
	rep := newFixture(t).use("realm/realms").report()
	var numbered, extra int
	for _, r := range rep.Results {
		if r.Extra {
			extra++
			continue
		}
		if r.ID != Catalog[numbered].ID || r.Status == "" || r.Title == "" {
			t.Fatalf("line %d = %+v", numbered, r)
		}
		numbered++
	}
	if numbered != 26 || extra != 43 { // + skill anim (总指挥 2026-12-31) + NPC asset IDs (CFG-X-NPC-ASSET) + code reuse (ISS-401) + event source classification (P2-D13) + exit pairs, objective types, main red line, source quality (P2-D08) + reconcile grace (ISS-396③) + spawn band holds its points (ISS-371) + quest point aggro (ISS-371) + faction views (P2-B19) + observations (P2-A21) + personal quest units (P2-A20) + quest accept trigger (P2-B20) + low realm HP regen node cap (ISS-360) + objective prerequisites (P2-B21) + escorts (P2-A18) + interact groups (P2-A19) + quest NPC QUEST service (2026-12-26) + loot ownership (P2-A12a, ISS-291) + potion effect (ISS-263④); unlock ids, dialogue, tutorial, settings, hazard, portal (P2-S02); 5 rule extras + the two map checks (P1-S05) + monster asset IDs (ISS-155) + scope, telegraph, map bake (P1-D06) + net timeouts (DEC-2026-116) + basic timing (P1-S07) + asset tx (P2-B04) + test rename (总指挥 2026-12-08)
		t.Fatalf("%d numbered lines, %d extra", numbered, extra)
	}
}

func TestFirstBatchRegistered(t *testing.T) {
	rep := newFixture(t).use("realm/realms").report()
	for _, id := range []string{"CFG-CHK-001", "CFG-CHK-002", "CFG-CHK-003", "CFG-CHK-004", "CFG-CHK-005", "CFG-CHK-006",
		"CFG-CHK-007", "CFG-CHK-013", "CFG-CHK-016", "CFG-CHK-020", "CFG-CHK-021", "CFG-CHK-023", "CFG-CHK-024"} {
		if s := line(rep, id).Status; s == StatusUnregistered {
			t.Errorf("%s is %s", id, s)
		}
	}
}

func TestStatusNoDataAndActive(t *testing.T) {
	rep := newFixture(t).use("realm/realms").report()
	if s := line(rep, "CFG-CHK-004").Status; s != StatusNoData {
		t.Errorf("CFG-CHK-004 with no soul data: %s", s)
	}
	if s := line(rep, "CFG-CHK-002").Status; s != StatusActive {
		t.Errorf("CFG-CHK-002 with realm data: %s", s)
	}
}

func TestDisabledShowsReason(t *testing.T) {
	rep := newFixture(t).use("realm/realms").report()
	if l := line(rep, "CFG-CHK-014"); l.Status != StatusDisabled || l.Reason == "" {
		t.Fatalf("CFG-CHK-014: %+v", l)
	}
	rep = newFixture(t).use("skill/skills").report()
	if l := line(rep, ExtraSkillBudget); l.Status != StatusDisabled || !strings.Contains(l.Reason, "skill.Params") {
		t.Fatalf("%s without a binding: %+v", ExtraSkillBudget, l)
	}
}

func TestValidatorReturnsOnlyBlocking(t *testing.T) {
	reg := New(
		Check{ID: "CFG-CHK-009", Level: LevelHigh, Run: func(*Context) []Finding {
			return []Finding{{Check: "CFG-CHK-009", Message: "warn", Blocking: false}}
		}},
		Check{ID: "CFG-CHK-002", Level: LevelBlocking, Run: func(*Context) []Finding {
			return []Finding{{Check: "CFG-CHK-002", Message: "stop", Blocking: true}}
		}},
	)
	snap, _ := newFixture(t).use("realm/realms").build()
	issues := reg.Validator(Context{})(snap)
	if len(issues) != 1 || issues[0].Check != "CFG-CHK-002" {
		t.Fatalf("validator issues %+v", issues)
	}
}

func TestLoaderUsesRegistry(t *testing.T) {
	f := newFixture(t)
	f.row("realm/realms", 0)["realm_id"] = "lianqi"
	f.row("realm/realm_nodes", 0)["realm_id"] = "nowhere"
	reg, tg, sm := repo(t)
	l := &gamedata.Loader{Schemas: reg, Validators: []gamedata.Validator{Default().Validator(Context{Schemas: reg, Targets: tg, StateMachines: sm})}}
	_, err := l.Load(f.write())
	if err == nil || !strings.Contains(err.Error(), "CFG-CHK-001") {
		t.Fatalf("loader accepted a dangling reference: %v", err)
	}
}

func TestBuildIssuesJoinTheirLine(t *testing.T) {
	f := newFixture(t)
	rows := f.rows("realm/realms")
	rows[1]["id"], rows[1]["realm_id"] = "lianqi", "lianqi"
	rep := f.report()
	mustFail(t, line(rep, "CFG-CHK-001").Findings, "CFG-CHK-001", "not unique")
}
