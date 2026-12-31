package check

// checkSkillAnim is CFG-X-SKILL-ANIM (总指挥 2026-12-31): skills.anim names
// an action of the monster's sprite atlas, played for the cast
// (CastStarted.anim), so only a monster skill (monster_owner set) may write
// it. Null or absent is the client's default attack.
func checkSkillAnim(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("skill/skills") {
		anim := str(r.Data, "anim")
		if anim == "" || str(r.Data, "monster_owner") != "" {
			continue
		}
		out = append(out, fail(ExtraSkillAnim, r, "/anim",
			"skill %s has anim %s but no monster_owner: anim is a monster sprite action, only monster skills may set it",
			str(r.Data, "skill_id"), anim))
	}
	return out
}
