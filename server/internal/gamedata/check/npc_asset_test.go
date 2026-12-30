package check

import "testing"

// An NPC's optional asset_bundle_id is
// CHR_NPC<npc_id without the npc_ prefix and underscores, upper case>_DEFAULT_SPRITE_V001,
// so the client can derive the world sprite from the snapshot's npc_id.

func npcAssetFixture(t *testing.T, id string, asset any) *fixture {
	f := newFixture(t).use("npc/npcs")
	r := f.row("npc/npcs", 0)
	r["id"], r["npc_id"] = id, id
	if asset == nil {
		delete(r, "asset_bundle_id")
	} else {
		r["asset_bundle_id"] = asset
	}
	f.setRows("npc/npcs", []map[string]any{r})
	return f
}

func TestNPCAssetIDMatchesNPC(t *testing.T) {
	for id, asset := range map[string]string{
		"npc_sh_01": "CHR_NPCSH01_DEFAULT_SPRITE_V001",
		"npc_qh_07": "CHR_NPCQH07_DEFAULT_SPRITE_V001",
		"npc_wl_02": "CHR_NPCWL02_DEFAULT_SPRITE_V001",
	} {
		mustPass(t, npcAssetFixture(t, id, asset).run(ExtraNPCAsset))
	}
}

// No asset_bundle_id means no art yet: nothing is checked.
func TestNPCAssetIDOptional(t *testing.T) {
	mustPass(t, npcAssetFixture(t, "npc_cy_01", nil).run(ExtraNPCAsset))
}

func TestNPCAssetIDRejected(t *testing.T) {
	cases := map[string]struct{ id, asset string }{
		"another npc's asset":    {"npc_sh_01", "CHR_NPCSH02_DEFAULT_SPRITE_V001"},
		"underscores kept":       {"npc_sh_01", "CHR_NPC_SH_01_DEFAULT_SPRITE_V001"},
		"prefix kept":            {"npc_sh_01", "CHR_NPCNPCSH01_DEFAULT_SPRITE_V001"},
		"bust instead of sprite": {"npc_sh_01", "CHR_NPC_SH01_BUST_V001"},
		"new version number":     {"npc_sh_01", "CHR_NPCSH01_DEFAULT_SPRITE_V002"},
		"monster resource":       {"npc_sh_01", "MON_SH01_DEFAULT_SPRITE_V001"},
		"old NPC domain":         {"npc_sh_01", "NPC_SH01_DEFAULT_SPRITE_V001"},
	}
	for name, c := range cases {
		fs := npcAssetFixture(t, c.id, c.asset).run(ExtraNPCAsset)
		t.Run(name, func(t *testing.T) { mustFail(t, fs, ExtraNPCAsset, c.id, c.asset) })
	}
}
