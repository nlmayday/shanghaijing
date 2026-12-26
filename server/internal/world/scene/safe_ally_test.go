package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// Safe zones and ally/self skills (总指挥 2026-12-26): offensive skills stay
// forbidden from a safe zone (SKILL_IN_SAFE_ZONE); an ALLY, ALLY_OR_SELF or
// SELF skill cast from a safe zone is allowed only when its resolved target
// stands in a safe zone too — inside to outside is refused with
// SKILL_TARGET_NOT_IN_SAFE_ZONE; outside to inside and on oneself are
// allowed.

var (
	inSafe   = geom.Pt{X: safeEdge - 1000, Y: start}
	inSafe2  = geom.Pt{X: safeEdge - 3000, Y: start}
	outSafe  = geom.Pt{X: safeEdge + 3000, Y: start}
	outSafe2 = geom.Pt{X: safeEdge + 1000, Y: start + 1000}
)

// safeRig is a cast rig on safeFlat with the caster on class's loadout
// (node 5) and bar, caster and peer placed at the given points.
func safeRig(t *testing.T, class, manual string, caster, peer geom.Pt, bar ...build.SkillID) *castRig {
	t.Helper()
	r := newCastRigOn(t, safeFlat{}, cast.Config{}, scene.Config{MapID: "w01"})
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: build.ClassID(class), Manual: build.ManualID(manual), Node: 5,
		Basic: build.SkillID(class + "_a0"), Bar: bar})
	r.sc.Place(r.pl, caster)
	r.sc.Place(r.peer, peer)
	r.tick()
	r.fr.take()
	return r
}

func TestSafeZoneAllySkills(t *testing.T) {
	for _, c := range []struct {
		name          string
		caster, peer  geom.Pt
		target        func(r *castRig) entity.ID
		want          pb.ErrorCode
		skill, class  string
		manual        string
	}{
		{name: "in to in", caster: inSafe, peer: inSafe2, target: peerOf, skill: "bcd_a2", class: "bcd", manual: "bcd_hui"},
		{name: "in to out", caster: inSafe, peer: outSafe, target: peerOf, skill: "bcd_a2", class: "bcd", manual: "bcd_hui",
			want: pb.ErrorCode_ERROR_CODE_SKILL_TARGET_NOT_IN_SAFE_ZONE},
		{name: "out to in", caster: outSafe2, peer: inSafe, target: peerOf, skill: "bcd_a2", class: "bcd", manual: "bcd_hui"},
		{name: "self by ID in safe zone", caster: inSafe, peer: outSafe, target: selfOf, skill: "bcd_a2", class: "bcd", manual: "bcd_hui"},
		{name: "self as target 0 in safe zone", caster: inSafe, peer: outSafe, target: noTarget, skill: "bcd_a2", class: "bcd", manual: "bcd_hui"},
		{name: "SELF skill in safe zone", caster: inSafe, peer: outSafe, target: noTarget, skill: "zyw_a2", class: "zyw", manual: "zyw_jin"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := safeRig(t, c.class, c.manual, c.caster, c.peer, build.SkillID(c.skill))
			if code := r.castTo(c.skill, c.target(r)); code != c.want {
				t.Fatalf("%s answered %v, want %v", c.skill, code, c.want)
			}
		})
	}
}

// Offensive skills stay forbidden from a safe zone.
func TestSafeZoneOffensiveStillRefused(t *testing.T) {
	r := safeRig(t, "bcd", "bcd_hui", inSafe, inSafe2, "bcd_a2")
	r.sc.Place(r.dummy, geom.Pt{X: safeEdge + 2000, Y: start})
	if code := r.castTo("bcd_a0", r.dummy.ID); code != pb.ErrorCode_ERROR_CODE_SKILL_IN_SAFE_ZONE {
		t.Fatalf("basic attack out of the safe zone answered %v, want SKILL_IN_SAFE_ZONE", code)
	}
}

func peerOf(r *castRig) entity.ID { return r.peer.ID }
func selfOf(r *castRig) entity.ID { return r.pl.ID }
func noTarget(*castRig) entity.ID { return 0 }
