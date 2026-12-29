// Package grantkey holds the one name both sides of the quest reward
// share: domain/reward writes the cultivation line of a reward and the
// world reads it to push CultivationChanged. It is a leaf (no imports) so
// the world may import it while domain never imports world.
package grantkey

// Cultivation is the name_key of the cultivation line in
// AssetCommandResult.grants (domain/reward writes it with the amount the
// realm credit committed; the scene reads it to push CultivationChanged).
const Cultivation = "loc.ui.hud.exp.label"
