package check

import "strings"

// npcAssetID is the world sprite resource ID of an NPC: the client derives it
// from the snapshot's npc_id, so a configured asset_bundle_id must be the same
// string. npc_sh_01 -> CHR_NPCSH01_DEFAULT_SPRITE_V001.
func npcAssetID(npcID string) string {
	obj := strings.ReplaceAll(strings.TrimPrefix(npcID, "npc_"), "_", "")
	return "CHR_NPC" + strings.ToUpper(obj) + "_DEFAULT_SPRITE_V001"
}

// checkNPCAssets is CFG-X-NPC-ASSET: an NPC's asset_bundle_id, when written,
// equals npcAssetID(npc_id). NPCs without art leave it out.
func checkNPCAssets(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("npc/npcs") {
		got := str(r.Data, "asset_bundle_id")
		if got == "" {
			continue
		}
		id := str(r.Data, "npc_id")
		if want := npcAssetID(id); got != want {
			out = append(out, fail(ExtraNPCAsset, r, "/asset_bundle_id",
				"npc %s has asset_bundle_id %s, want %s", id, got, want))
		}
	}
	return out
}
