package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// CastStarted.anim (总指挥 2026-12-31) is the cast skill's skills.anim: the
// sprite atlas action the client plays for a monster skill; empty for a
// skill without one (the client's default attack). The live event and the
// casting field of an entity entering view carry the same value.
func TestCastStartedAnim(t *testing.T) {
	for _, c := range []struct {
		skill build.SkillID
		want  string
	}{
		{"w02_miasma_m208", "attack_miasma"},
		{"w02_pounce_m208", "attack_pounce"},
		{"w02_tide_m208", "attack_tide"},
		{"n02_bolt_m208", ""},
	} {
		t.Run(string(c.skill), func(t *testing.T) {
			r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
			r.dummy.Template = "m208"
			r.mobCastTick(t, c.skill)
			var got *pb.CastStarted
			for _, u := range updates(r.fr.take()) {
				for _, e := range u.GetEvents() {
					if cs := e.GetCastStarted(); cs != nil && cs.CasterEntityId == uint64(r.dummy.ID) {
						got = cs
					}
				}
			}
			if got == nil || got.Anim != c.want {
				t.Fatalf("live CastStarted %v, want anim %q", got, c.want)
			}
			if in := wsync.CastStarted(r.dummy, r.at(), false); in == nil || in.Anim != c.want {
				t.Fatalf("entering-view casting %v, want anim %q", in, c.want)
			}
		})
	}
}

// mobCastTick runs one tick in which the dummy starts skill on the player
// in the AI phase (the monster cast path ai.Host.Cast takes), so the
// CastStarted goes out in that tick's sync.
func (r *castRig) mobCastTick(t *testing.T, skill build.SkillID) {
	t.Helper()
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI} {
		r.sc.Phase(tk, p)
	}
	if code := r.sc.Cast(r.dummy, skill, r.pl.ID); code != 0 {
		t.Fatalf("dummy cast %s: %v", skill, code)
	}
	for _, p := range []zone.Phase{zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
}
