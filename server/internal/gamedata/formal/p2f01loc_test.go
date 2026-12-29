package formal

import (
	"testing"
)

// P2-F01 text keys: every class skill, status, manual and the lianqi/zhuji
// node passives carries a non-empty name key and description key that follow
// the loc.<domain>.<id>.<field> convention, and no key is used twice.
func TestP2F01LocKeys(t *testing.T) {
	seen := map[string]string{}
	check := func(owner, field, key, want string) {
		t.Helper()
		if key == "" {
			t.Errorf("%s: %s is empty", owner, field)
			return
		}
		if key != want {
			t.Errorf("%s: %s = %q, want %q", owner, field, key, want)
		}
		if prev, dup := seen[key]; dup {
			t.Errorf("%s: %s %q already used by %s", owner, field, key, prev)
		}
		seen[key] = owner + "." + field
	}

	classSkills := 0
	for _, r := range table(t, "skill/skills") {
		if r["class_owner"] == nil {
			continue
		}
		classSkills++
		id := str(r["id"])
		check("skill "+id, "name_key", str(r["name_key"]), "loc.skill."+id+".name")
		check("skill "+id, "desc_key", str(r["desc_key"]), "loc.skill."+id+".desc")
	}
	if classSkills != 32 {
		t.Errorf("%d class skills, want 32", classSkills)
	}

	for _, r := range table(t, "skill/status") {
		id := str(r["id"])
		check("status "+id, "display_name_key", str(r["display_name_key"]), "loc.status."+id+".name")
		check("status "+id, "desc_key", str(r["desc_key"]), "loc.status."+id+".desc")
	}

	effects := byKey(t, table(t, "skill/effects"), "id")
	manuals := table(t, "skill/manuals")
	if len(manuals) != 8 {
		t.Fatalf("%d manuals, want 8", len(manuals))
	}
	nodes := 0
	for _, r := range manuals {
		id := str(r["id"])
		check("manual "+id, "display_name_key", str(r["display_name_key"]), "loc.manual."+id+".name")
		check("manual "+id, "desc_key", str(r["desc_key"]), "loc.manual."+id+".desc")
		for _, raw := range list(r["passive_nodes"]) {
			n := obj(raw)
			if realm := str(n["realm_id"]); realm != "lianqi" && realm != "zhuji" {
				continue
			}
			for _, eid := range strs(n["effect_ids"]) {
				nodes++
				e := effects[eid]
				check("effect "+eid, "display_name_key", str(e["display_name_key"]), "loc.effect."+eid+".name")
				check("effect "+eid, "desc_key", str(e["desc_key"]), "loc.effect."+eid+".desc")
			}
		}
	}
	if nodes != 16 {
		t.Errorf("%d lianqi/zhuji passives, want 16", nodes)
	}
}
