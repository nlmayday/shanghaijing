package check

import "testing"

// CFG-X-SKILL-ANIM (总指挥 2026-12-31): skills.anim names the monster sprite
// atlas action the client plays for the cast, so only a monster skill
// (monster_owner set) may write it; null or absent is the default attack.

// skillAnimFixture sets anim on the example row of the given owner kind
// (row 0 is a class skill, row 1 a monster skill).
func skillAnimFixture(t *testing.T, row int, anim any) *fixture {
	f := newFixture(t).use("skill/skills")
	f.row("skill/skills", row)["anim"] = anim
	return f
}

func TestSkillAnimOnMonsterSkillPasses(t *testing.T) {
	mustPass(t, skillAnimFixture(t, 1, "attack_miasma").run(ExtraSkillAnim))
	mustPass(t, skillAnimFixture(t, 1, nil).run(ExtraSkillAnim))
	mustPass(t, skillAnimFixture(t, 0, nil).run(ExtraSkillAnim))
	mustPass(t, newFixture(t).use("skill/skills").run(ExtraSkillAnim))
}

func TestSkillAnimOnClassSkillBlocks(t *testing.T) {
	fs := skillAnimFixture(t, 0, "attack_miasma").run(ExtraSkillAnim)
	mustFail(t, fs, ExtraSkillAnim, "anim", "monster_owner", "attack_miasma")
}
