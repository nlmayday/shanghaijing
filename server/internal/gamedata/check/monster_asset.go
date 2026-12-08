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

// artType is the asset type segment of a codex art resource ID.
const artType = "ART"

// monsterArtPrefix is MON_<template object>_, the part every resource of
// the template shares.
func monsterArtPrefix(templateID string) string {
	return strings.TrimSuffix(monsterAssetID(templateID), "DEFAULT_SPRITE_V001")
}

// monsterArtOK reports whether art is a codex art resource of the template:
// MON_<template object>_<variant>_ART_V<nnn> (variant and version free, the
// object is the sprite's). The resource ID form is the schema's and its
// existence in the asset manifest CFG-CHK-011's (art_id is a resource_id).
func monsterArtOK(templateID, art string) bool {
	rest, ok := strings.CutPrefix(art, monsterArtPrefix(templateID))
	parts := strings.Split(rest, "_")
	return ok && len(parts) == 3 && parts[1] == artType
}

// checkMonsterAssets is CFG-X-MONSTER-ASSET: every monster template's
// asset_bundle_id equals monsterAssetID(id), and an art_id, when written, is
// an ART resource of the same object.
func checkMonsterAssets(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("monster/monster_templates") {
		id := str(r.Data, "id")
		if want, got := monsterAssetID(id), str(r.Data, "asset_bundle_id"); got != want {
			out = append(out, fail(ExtraMonsterAsset, r, "/asset_bundle_id",
				"template %s has asset_bundle_id %s, want %s", id, got, want))
		}
		if art := str(r.Data, "art_id"); art != "" && !monsterArtOK(id, art) {
			out = append(out, fail(ExtraMonsterAsset, r, "/art_id",
				"template %s has art_id %s, want an ART resource of the same object (%s<variant>_ART_V<nnn>)",
				id, art, monsterArtPrefix(id)))
		}
	}
	return out
}
