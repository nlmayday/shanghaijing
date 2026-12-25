package check

import "testing"

// Zone telegraphs (前端 P2-C15, keys registered under DEC-153) are circle
// variants: fx_telegraph_zone_<type> draws a circle from the hit radius with
// the zone's edge style, so it needs a CIRCLE shape and a radius.
func TestZoneTelegraphIsACircle(t *testing.T) {
	for _, k := range []string{"fx_telegraph_zone_poison", "fx_telegraph_zone_fire", "fx_telegraph_zone_heal"} {
		t.Run(k, func(t *testing.T) {
			mustPass(t, telegraphFixture(t, "CIRCLE", 3.0, nil, nil, nil, k).run(ExtraSkillTelegraph))
		})
	}
	for name, c := range map[string]struct {
		f    *fixture
		want string
	}{
		"zone on a sector":  {telegraphFixture(t, "SECTOR", 6.0, nil, nil, int64(90), "fx_telegraph_zone_poison"), "SECTOR"},
		"zone on single":    {telegraphFixture(t, "SINGLE", nil, nil, nil, nil, "fx_telegraph_zone_fire"), "SINGLE"},
		"zone, no radius":   {telegraphFixture(t, "CIRCLE", nil, nil, nil, nil, "fx_telegraph_zone_heal"), "radius"},
		"unknown zone type": {telegraphFixture(t, "CIRCLE", 3.0, nil, nil, nil, "fx_telegraph_zone_ice"), "fx_telegraph_zone_ice"},
	} {
		t.Run(name, func(t *testing.T) {
			id := rowID(c.f.context().Snap.TableRows("skill/skills")[0])
			mustFail(t, c.f.run(ExtraSkillTelegraph), ExtraSkillTelegraph, "skill/skills", id, c.want)
		})
	}
}
