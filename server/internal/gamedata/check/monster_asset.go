package check

import "strings"

// monsterAssetID is the sprite resource ID of a monster template: the client
// derives it from the snapshot's template_id, so the configured
// asset_bundle_id must be the same string (ISS-155②, SKL_ icon rule's twin).
// The test dummy has no template row; its ID MON_TESTDUMMY_DEFAULT_SPRITE_V001
// (ISS-149) follows the same rule, so no exception is needed.
func monsterAssetID(templateID string) string {
	return "MON_" + strings.ToUpper(strings.ReplaceAll(templateID, "_", "")) + "_DEFAULT_SPRITE_V001"
}

// checkMonsterAssets is CFG-X-MONSTER-ASSET: every monster template's
// asset_bundle_id equals monsterAssetID(id).
func checkMonsterAssets(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("monster/monster_templates") {
		id := str(r.Data, "id")
		if want, got := monsterAssetID(id), str(r.Data, "asset_bundle_id"); got != want {
			out = append(out, fail(ExtraMonsterAsset, r, "/asset_bundle_id",
				"template %s has asset_bundle_id %s, want %s", id, got, want))
		}
	}
	return out
}
