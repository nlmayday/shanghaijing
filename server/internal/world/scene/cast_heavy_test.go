package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// CastStarted.heavy marks a heavy skill (feel.hit_heavy or
// budget.heavy_burst tag) and stays false for a plain one.
func TestCastStartedHeavyFlag(t *testing.T) {
	for _, c := range []struct {
		skill build.SkillID
		want  bool
	}{{"qmj_s1", true}, {"qmj_a1", false}} {
		r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
		r.tick(r.submit(string(c.skill), r.dummy.ID))
		var got *pb.CastStarted
		for _, u := range updates(r.fr.take()) {
			for _, e := range u.GetEvents() {
				if cs := e.GetCastStarted(); cs != nil {
					got = cs
				}
			}
		}
		if got == nil || got.Heavy != c.want {
			t.Errorf("%s: CastStarted %v, want heavy %v", c.skill, got, c.want)
		}
	}
}
