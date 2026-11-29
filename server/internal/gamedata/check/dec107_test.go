package check

import "testing"

// DEC-2026-107④: a projectile skill (collision PROJECTILE, ISS-137) must give
// projectile_speed_mm_per_s; other skills leave it empty (instant hit).
// CFG-CHK-017 enforces the schema's x-when.

func projectileFixture(t *testing.T, collision string, speed any) *fixture {
	f := newFixture(t).use("skill/skills")
	r := f.row("skill/skills", 0)
	r["collision"] = collision
	if speed != nil {
		r["projectile_speed_mm_per_s"] = speed
	}
	return f
}

func TestDEC107ProjectileSkillNeedsSpeed(t *testing.T) {
	mustFail(t, projectileFixture(t, "PROJECTILE", nil).run("CFG-CHK-017"), "CFG-CHK-017", "projectile_speed_mm_per_s")
	mustFail(t, projectileFixture(t, "NONE", int64(12000)).run("CFG-CHK-017"), "CFG-CHK-017", "projectile_speed_mm_per_s")
	mustPass(t, projectileFixture(t, "PROJECTILE", int64(12000)).run("CFG-CHK-017"))
	mustPass(t, projectileFixture(t, "NONE", nil).run("CFG-CHK-017"))
}
