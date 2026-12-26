package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

// Line of sight through the scene on w01 (总指挥 2026-12-26): only map
// blockers hide; the cliff blk_qh_1's south-west corner stands between
// the caster and the "hidden" spot, the "open" spot is round the corner.
var (
	sightFrom   = geom.Pt{X: 9000, Y: 59000}
	sightHidden = geom.Pt{X: 4600, Y: 62800} // 5.8 m, behind the corner
	sightOpen   = geom.Pt{X: 4000, Y: 58200} // 5.1 m, clear
)

// sightRig is a 百草归元 caster (bcd, manual bcd_hui, node 5: basic bcd_a0
// 7 m, ground bcd_a1 6 m, ally heal bcd_a2 7 m) on w01 at sightFrom.
func sightRig(t *testing.T) *castRig {
	t.Helper()
	m, _, _, _ := w01Spawn(t)
	for _, p := range []geom.Pt{sightFrom, sightHidden, sightOpen} {
		if !m.Standable(p) || m.InSafeZone(p) {
			t.Fatalf("fixture point %v standable %v, safe %v", p, m.Standable(p), m.InSafeZone(p))
		}
	}
	if !m.SegmentBlocked(sightFrom, sightHidden) || m.SegmentBlocked(sightFrom, sightOpen) {
		t.Fatal("fixture: the corner must hide sightHidden and not sightOpen")
	}
	r, _ := healRigOn(t, m, nil, nil, nil)
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "bcd", Manual: "bcd_hui", Node: 5, Basic: "bcd_a0", Bar: []build.SkillID{"bcd_a1", "bcd_a2"}})
	r.pl.Move = move.NewMover(sightFrom, 0, 0)
	r.tick()
	r.fr.take()
	return r
}

func place(e *entity.Entity, p geom.Pt) { e.Move = move.NewMover(p, 0, 0) }

// castPoint submits a ground skill at p and runs past its commit point.
func (r *castRig) castPoint(skill string, p geom.Pt) pb.ErrorCode {
	r.seq++
	env := &pb.Envelope{RequestId: "req-" + skill, Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
		CastSeq: r.seq, SkillId: skill, TargetPosition: &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}}}}
	r.tick(env)
	code := pb.ErrorCode(0)
	for _, e := range r.fr.take() {
		if er := e.GetError(); er != nil {
			code = er.Code
		}
	}
	for range 12 {
		r.tick()
	}
	return code
}

func TestSightBasicAttackBehindCliff(t *testing.T) {
	r := sightRig(t)
	place(r.dummy, sightHidden)
	if code := r.castTo("bcd_a0", r.dummy.ID); code != pb.ErrorCode_ERROR_CODE_SKILL_NO_LINE_OF_SIGHT {
		t.Fatalf("bcd_a0 behind the cliff answered %v, want SKILL_NO_LINE_OF_SIGHT", code)
	}
	if r.dummy.Combat.HP != 1_000_000 {
		t.Errorf("hidden monster took damage: HP %d", r.dummy.Combat.HP)
	}
}

func TestSightBasicAttackClear(t *testing.T) {
	r := sightRig(t)
	place(r.dummy, sightOpen)
	if code := r.castTo("bcd_a0", r.dummy.ID); code != 0 {
		t.Fatalf("bcd_a0 in the open answered %v", code)
	}
}

func TestSightAllyHealBehindCliff(t *testing.T) {
	r := sightRig(t)
	place(r.peer, sightHidden)
	if code := r.castTo("bcd_a2", r.peer.ID); code != pb.ErrorCode_ERROR_CODE_SKILL_NO_LINE_OF_SIGHT {
		t.Fatalf("bcd_a2 on an ally behind the cliff answered %v, want SKILL_NO_LINE_OF_SIGHT", code)
	}
	place(r.peer, sightOpen)
	if code := r.castTo("bcd_a2", r.peer.ID); code != 0 {
		t.Fatalf("bcd_a2 on an ally in the open answered %v", code)
	}
}

func TestSightAllyOrSelfOnSelf(t *testing.T) {
	r := sightRig(t)
	if code := r.castTo("bcd_a2", 0); code != 0 {
		t.Fatalf("bcd_a2 on self answered %v (no sight line to oneself)", code)
	}
}

func TestSightGroundPointBehindCliff(t *testing.T) {
	r := sightRig(t)
	if code := r.castPoint("bcd_a1", sightHidden); code != pb.ErrorCode_ERROR_CODE_SKILL_NO_LINE_OF_SIGHT {
		t.Fatalf("bcd_a1 behind the cliff answered %v, want SKILL_NO_LINE_OF_SIGHT", code)
	}
	if code := r.castPoint("bcd_a1", sightOpen); code != 0 {
		t.Fatalf("bcd_a1 in the open answered %v", code)
	}
}
