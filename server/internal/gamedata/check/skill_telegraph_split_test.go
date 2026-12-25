package check

import "testing"

// Controller ruling 2026-12-25: who needs a warning depends on the caster.
// (a) monster skill with a windup; (b) player or soul skill with a hit shape
// and a windup; (c) a heavy-tagged skill always. Errors, whatever the stage
// scope says; the old windup threshold gates nothing.

func splitFixture(t *testing.T, monster bool, shape string, windup int64, tags []any, asset any) *fixture {
	t.Helper()
	var radius any
	if shape == "CIRCLE" {
		radius = 2.5
	}
	f := telegraphFixture(t, shape, radius, nil, nil, nil, asset)
	r := f.row("skill/skills", 0)
	r["windup_ms"], r["hit_timing"], r["tags"] = windup, "ON_COMMIT", tags
	r["monster_owner"], r["soul_owner"] = nil, nil
	if monster {
		r["monster_owner"] = "m_test"
	}
	return f
}

func TestSkillTelegraphByCaster(t *testing.T) {
	heavy := []any{"feel.hit_heavy"}
	circle := "fx_telegraph_circle"
	cases := []struct {
		name    string
		f       *fixture
		wantErr bool
	}{
		{"monster NONE windup, no asset", splitFixture(t, true, "NONE", 600, nil, nil), true},
		{"monster NONE windup, circle", splitFixture(t, true, "NONE", 600, nil, circle), false},
		{"monster NONE short windup, no asset", splitFixture(t, true, "NONE", 100, nil, nil), true},
		{"monster NONE no windup", splitFixture(t, true, "NONE", 0, nil, nil), false},
		{"monster single short windup, no asset", splitFixture(t, true, "SINGLE", 100, nil, nil), true},
		{"player circle short windup, no asset", splitFixture(t, false, "CIRCLE", 100, nil, nil), true},
		{"player single windup, no asset", splitFixture(t, false, "SINGLE", 200, nil, nil), true},
		{"player NONE windup passes", splitFixture(t, false, "NONE", 400, nil, nil), false},
		{"player NONE windup with ground circle is a mismatch", splitFixture(t, false, "NONE", 400, nil, circle), true},
		{"player NONE heavy, no asset", splitFixture(t, false, "NONE", 400, heavy, nil), true},
		{"player NONE heavy, circle", splitFixture(t, false, "NONE", 400, heavy, circle), true},
		{"player NONE heavy no windup, no asset", splitFixture(t, false, "NONE", 0, heavy, nil), true},
		{"player circle heavy no windup, no asset", splitFixture(t, false, "CIRCLE", 0, heavy, nil), true},
		{"player circle heavy, circle", splitFixture(t, false, "CIRCLE", 300, heavy, circle), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fs := c.f.run(ExtraSkillTelegraph)
			if c.wantErr {
				id := rowID(c.f.context().Snap.TableRows("skill/skills")[0])
				mustFail(t, fs, ExtraSkillTelegraph, "skill/skills", id)
				return
			}
			mustPass(t, fs)
		})
	}
}

func TestSkillTelegraphMissingBlocksOutsideScope(t *testing.T) {
	f := splitFixture(t, true, "NONE", 600, nil, nil)
	id := rowID(f.context().Snap.TableRows("skill/skills")[0])
	mustFail(t, runTelegraph(scopedTelegraphContext(f, "some_other_skill")), ExtraSkillTelegraph, "skill/skills", id, "telegraph_asset")
}
