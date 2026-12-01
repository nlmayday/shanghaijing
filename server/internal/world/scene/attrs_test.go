package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// body is a test provider: fixed permanent sources.
type body map[attr.StatID]int64

func (body) ProviderKey() attr.ProviderKey {
	return attr.ProviderKey{Kind: attr.ProviderRealm, ID: "body"}
}
func (b body) AppendSources(dst []attr.Source) ([]attr.Source, error) {
	for _, id := range attr.AllStats() {
		if v, ok := b[id]; ok {
			dst = append(dst, attr.Source{ID: attr.SourceID("body." + id), Stat: id, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: v})
		}
	}
	return dst, nil
}

type attrRig struct {
	sc *scene.Scene
	pl *entity.Entity
	fr *frames
	n  uint64
}

func newAttrRig(t *testing.T) *attrRig {
	t.Helper()
	p := attr.Params{FormulaVersion: "t", CapVersion: "t"}
	r := &attrRig{fr: &frames{}}
	r.sc = newScene(t, flat{}, scene.Config{Attr: &p, Downlink: r.fr})
	pl, err := r.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Alive: true,
		Move: move.NewMover(geom.Pt{X: start, Y: start}, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	pl.Attrs.Put(body{attr.StatHPMax: 1000, attr.StatMPMax: 90, attr.StatMPRegen: 150, attr.StatMoveSpeed: 5000, attr.StatDef: 30})
	r.pl = pl
	return r
}

func (r *attrRig) tick() []*pb.Envelope {
	r.n++
	tk := zone.Tick{Seq: r.n, At: num.Millis(50 * r.n)}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
	return r.fr.take()
}

// P1-A08 completion: with unchanged sources, 100 ticks call the attribute
// aggregation zero times; a source change recomputes once and tells the
// player which stats changed.
func TestSceneAggregatesOnlyOnChange(t *testing.T) {
	r := newAttrRig(t)
	r.tick()
	if get := r.pl.Speed(); get != 5000 {
		t.Fatalf("speed %d after the first tick", get)
	}
	n := r.sc.AttrCalls()
	for i := 0; i < 100; i++ {
		r.tick()
	}
	if r.sc.AttrCalls() != n {
		t.Fatalf("aggregation calls %d → %d over 100 unchanged ticks", n, r.sc.AttrCalls())
	}
	r.pl.Attrs.Put(attrs.GM{Sources: []attr.Source{{ID: "gm.def", Stat: attr.StatDef, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: 5}}})
	fr := r.tick()
	if r.sc.AttrCalls() == n {
		t.Fatal("source change not recomputed")
	}
	if len(fr) != 1 {
		t.Fatalf("frames %v", fr)
	}
	evs := fr[0].GetWorldTickUpdate().GetEvents()
	if len(evs) != 1 {
		t.Fatalf("events %v", evs)
	}
	as := evs[0].GetAttributesSync()
	if len(as.GetStats()) != 1 || as.GetStats()[0].GetStatId() != "DEF" || as.GetStats()[0].GetValue() != 35 ||
		as.GetPanelVersion() != r.pl.Stats.PanelVersion {
		t.Fatalf("attributes sync %v", as)
	}
}

// Mana regenerates by MP_REGEN each second on the loop: 1.5% of 90 MP per
// second is 13 whole MP after 10 s, fractions carried exactly.
func TestSceneMPRegen(t *testing.T) {
	r := newAttrRig(t)
	r.tick() // panel; regen counts from here
	r.pl.Combat.MP = 0
	for i := 0; i < 200; i++ {
		r.tick()
	}
	if r.pl.Combat.MP != 13 {
		t.Fatalf("MP %d after 10 s, want 13", r.pl.Combat.MP)
	}
	r.pl.Alive = false
	r.pl.Combat.MP = 0
	for i := 0; i < 40; i++ {
		r.tick()
	}
	if r.pl.Combat.MP != 0 {
		t.Fatalf("dead entity regenerated to %d", r.pl.Combat.MP)
	}
}

// A move speed bonus changes the effective speed the server moves the player
// by; the player is told that value (not a client formula) with the panel sync.
func TestAttributesSyncCarriesEffectiveMoveSpeed(t *testing.T) {
	r := newAttrRig(t)
	r.tick()
	r.pl.Attrs.Put(attrs.GM{Sources: []attr.Source{{ID: "gm.slow", Stat: attr.StatMoveSpeedBonus, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: -3000}}})
	fr := r.tick()
	if len(fr) != 1 {
		t.Fatalf("frames %v", fr)
	}
	var as *pb.AttributesSync
	for _, ev := range fr[0].GetWorldTickUpdate().GetEvents() {
		if a := ev.GetAttributesSync(); a != nil {
			as = a
		}
	}
	want := attr.EffectiveMoveSpeed(r.pl.Stats)
	if want != r.pl.Speed() || want == 5000 {
		t.Fatalf("fixture: effective %d, entity speed %d", want, r.pl.Speed())
	}
	if as == nil || as.GetEffectiveMoveSpeedMmS() != want {
		t.Fatalf("attributes sync %v, want effective speed %d", as, want)
	}
}
