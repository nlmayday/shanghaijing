package check

import "testing"

// ISS-155②: a monster template's asset_bundle_id is
// MON_<id without underscores, upper case>_DEFAULT_SPRITE_V001, so the client
// can derive the sprite from the snapshot's template_id.

func monsterAssetFixture(t *testing.T, id, asset string) *fixture {
	f := newFixture(t).use("monster/monster_templates")
	r := f.row("monster/monster_templates", 0)
	r["id"], r["monster_id"], r["asset_bundle_id"] = id, id, asset
	f.setRows("monster/monster_templates", []map[string]any{r})
	return f
}

func TestMonsterAssetIDMatchesTemplate(t *testing.T) {
	for id, asset := range map[string]string{
		"m101":           "MON_M101_DEFAULT_SPRITE_V001",
		"qingqiu_fox_a1": "MON_QINGQIUFOXA1_DEFAULT_SPRITE_V001",
		"testdummy":      "MON_TESTDUMMY_DEFAULT_SPRITE_V001",
	} {
		mustPass(t, monsterAssetFixture(t, id, asset).run(ExtraMonsterAsset))
	}
}

func TestMonsterAssetIDRejected(t *testing.T) {
	cases := map[string]struct{ id, asset string }{
		"another template's asset": {"m101", "MON_M102_DEFAULT_SPRITE_V001"},
		"underscores kept":         {"qingqiu_fox", "MON_QINGQIU_FOX_DEFAULT_SPRITE_V001"},
		"other variant":            {"m101", "MON_M101_BODY_SPRITE_V001"},
		"atlas instead of sprite":  {"m101", "MON_M101_DEFAULT_ATLAS_V001"},
		"new version number":       {"m101", "MON_M101_DEFAULT_SPRITE_V002"},
	}
	for name, c := range cases {
		fs := monsterAssetFixture(t, c.id, c.asset).run(ExtraMonsterAsset)
		t.Run(name, func(t *testing.T) { mustFail(t, fs, ExtraMonsterAsset, c.id, c.asset) })
	}
}
