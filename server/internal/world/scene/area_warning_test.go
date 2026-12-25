package scene_test

import (
	"errors"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-S07d (ISS-332①): a damage area no cast announced cannot be spawned
// without a ground warning; with one, the players who can see the area get
// the warning on the spawn tick and the first damage tick lands exactly at
// lands_at, never earlier.

// next is the tick the rig runs next (events of it are flushed by tick()).
func (r *castRig) next() zone.Tick { return zone.Tick{Seq: r.n + 1, At: r.at() + 50} }

func TestUnwarnedNonSkillDamageAreaRefused(t *testing.T) {
	r, log := areaRig(t, nil, nil)
	at := r.pl.Move.Pos()
	mech := &scene.GroundWarning{Reason: pb.GroundWarningReason_GROUND_WARNING_REASON_MECHANIC, Lead: 600}
	for name, spec := range map[string]scene.AreaSpec{
		"no warning":      {Effect: "t_field", Shape: circle(at, 1000)},
		"unknown skill":   {Effect: "t_field", Skill: "no_such_skill", Shape: circle(at, 1000)},
		"zero lead":       {Effect: "t_field", Shape: circle(at, 1000), Warning: &scene.GroundWarning{Reason: mech.Reason}},
		"no reason":       {Effect: "t_field", Shape: circle(at, 1000), Warning: &scene.GroundWarning{Lead: 600}},
		"not damage kind": {Effect: "t_heal_field", Shape: circle(at, 1000), Warning: mech},
	} {
		if _, err := r.sc.SpawnArea(r.next(), r.dummy, spec); !errors.Is(err, scene.ErrUnwarnedArea) {
			t.Errorf("%s: err %v, want ErrUnwarnedArea", name, err)
		}
	}
	r.ticks(60)
	if n := len(periodic(log, r.pl.ID)); n != 0 {
		t.Fatalf("a refused area landed %d ticks", n)
	}
	for _, env := range r.fr.take() {
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if ev.GetGroundWarning() != nil {
				t.Fatalf("a refused area sent a warning %v", ev)
			}
		}
	}
}

func TestWarnedAreaWarnsVisibleThenLands(t *testing.T) {
	r, log := areaRig(t, nil, nil)
	farPl := r.player(t, geom.Pt{X: start + 60_000, Y: start}) // beyond the 44 m leave radius
	farPl.Conn = "c7"
	r.tick()
	r.fr.take()
	at := r.pl.Move.Pos()
	tk := r.next()
	const lead num.Millis = 600
	spec := scene.AreaSpec{Effect: "t_field", Shape: circle(at, 1000),
		Warning: &scene.GroundWarning{Reason: pb.GroundWarningReason_GROUND_WARNING_REASON_MECHANIC, Lead: lead, Cue: "fx_telegraph_circle"}}
	id, err := r.sc.SpawnArea(tk, r.dummy, spec)
	if err != nil {
		t.Fatal(err)
	}
	r.tick()
	got := map[string]*pb.GroundWarning{}
	for i, env := range r.fr.list {
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if w := ev.GetGroundWarning(); w != nil {
				got[string(r.fr.conns[i])] = w
			}
		}
	}
	r.fr.take()
	if got["c7"] != nil || got["c9"] == nil || got["c8"] == nil {
		t.Fatalf("warnings by connection %v, want c9 and c8 (in view), not c7", got)
	}
	w := got["c9"]
	if w.GetWarningId() != id || w.GetSourceEntityId() != uint64(r.dummy.ID) ||
		w.GetReason() != pb.GroundWarningReason_GROUND_WARNING_REASON_MECHANIC ||
		w.GetStartsAtUnixMs() != int64(tk.At) || w.GetLandsAtUnixMs() != int64(tk.At+lead) {
		t.Fatalf("warning %v", w)
	}
	sh := w.GetShape()
	if sh.GetKind() != pb.ShapeKind_SHAPE_KIND_CIRCLE || sh.GetRadiusMm() != 1000 || sh.GetCueId() != "fx_telegraph_circle" ||
		int64(sh.GetOrigin().GetXMm()) != at.X || int64(sh.GetOrigin().GetYMm()) != at.Y {
		t.Fatalf("warning shape %v", sh)
	}
	var first num.Millis
	for r.at() < tk.At+5000 {
		r.tick()
		if first == 0 && len(periodic(log, r.pl.ID)) > 0 {
			first = r.at()
		}
	}
	if first != tk.At+lead {
		t.Fatalf("first damage at %d, want lands_at %d", first, tk.At+lead)
	}
	if n := len(periodic(log, r.pl.ID)); n != 5 {
		t.Fatalf("%d ticks, want floor(5 s ÷ 1 s) = 5 from lands_at", n)
	}
}
