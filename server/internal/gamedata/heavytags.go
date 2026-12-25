package gamedata

// HeavyTags are the skill row tags of a heavy ability: the hit-feel tag and
// the budget class heavy_burst. The single source for the data check
// CFG-X-SKILL-TELEGRAPH and the runtime CastStarted.heavy flag.
var HeavyTags = []string{"feel.hit_heavy", "budget.heavy_burst"}

// HitHeavyTag is the skill tag that makes a skill's hits heavy (DamageDealt
// hit_weight, P1-S07); it is the first of HeavyTags.
const HitHeavyTag = "feel.hit_heavy"
