package scene_test

import (
	"cmp"
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// P2-S07c follow-up (UI-CHAR-002): AttributeDetailRequest answers the full
// AttributeDetailView with the request_id; while subscribed every whole
// recomputation pushes the view with an empty request_id and the panel
// version of the same AttributesSync (02_requirements/05 §10.5).

// newAttrDetailRig is the gear rig with the skill book, so effects add sources.
func newAttrDetailRig(t *testing.T) *gearRig {
	t.Helper()
	bk, b, _ := combatKit(t)
	r := &gearRig{t: t, fr: &frames{}, k: &useKernel{}}
	g, err := assets.New(assets.Config{Kernel: r.k, Downlink: r.fr})
	if err != nil {
		t.Fatal(err)
	}
	r.gate = g
	gc := &scene.GearConfig{Items: b.Item.Params,
		Reload: func(c port.CharacterID) { r.reloads = append(r.reloads, c) }}
	r.sc = newScene(t, flat{}, scene.Config{MapID: "w01", Downlink: r.fr, Assets: g, Attr: &b.Attr.Params,
		Session: &session.Rules{PVE: 5000, PVP: 10_000}, Gear: gc, Skills: cast.New(bk, cast.Config{})})
	an, err := realm.Anchors(b.Realm.Params, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.pl, err = r.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Alive: true,
		Move: move.NewMover(geom.Pt{X: start, Y: start}, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	r.pl.Skills = entity.Loadout{Class: "qmj", Node: 1}
	r.pl.Attrs.SetAnchors(an)
	r.pl.Attrs.Put(attrs.Realm{Params: b.Realm.Params, Node: 1, Class: "qmj", Base: formalCombat.base})
	g.Track(9, "c9")
	r.tick()
	r.fr.take()
	return r
}

func detailReq(req string, on bool) *pb.Envelope {
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AttributeDetailRequest{
		AttributeDetailRequest: &pb.AttributeDetailRequest{Subscribe: on}}}
}

func detailViews(envs []*pb.Envelope) []*pb.Envelope {
	var out []*pb.Envelope
	for _, env := range envs {
		if env.GetAttributeDetailView() != nil {
			out = append(out, env)
		}
	}
	return out
}

func (r *gearRig) wear(version uint64, pieces ...port.GearPiece) []*pb.Envelope {
	r.sc.GearLoaded(r.now(), 9, port.Gear{Version: version, Pieces: pieces}, nil)
	return r.tick()
}

// checkView checks a view against the entity: every stat once in §2.1
// order with the panel value, sources in (group, source_id) order adding up
// to the value, overflow the sum of the source overflows, each source's
// overflow its raw minus effective value.
func checkView(t *testing.T, v *pb.AttributeDetailView, e *entity.Entity) {
	t.Helper()
	if v.GetPanelVersion() != e.Stats.PanelVersion {
		t.Fatalf("view version %d, panel %d", v.GetPanelVersion(), e.Stats.PanelVersion)
	}
	ids := attr.AllStats()
	if len(v.GetAttributes()) != len(ids) {
		t.Fatalf("%d attributes, want %d", len(v.GetAttributes()), len(ids))
	}
	for i, d := range v.GetAttributes() {
		if d.GetStatId() != string(ids[i]) {
			t.Fatalf("attribute %d is %s, want %s", i, d.GetStatId(), ids[i])
		}
		if d.GetValue() != e.Stats.Values[i] {
			t.Errorf("%s: value %d, panel %d", ids[i], d.GetValue(), e.Stats.Values[i])
		}
		var sum, over int64
		for k, s := range d.GetSources() {
			sum += s.GetEffectiveValue()
			over += s.GetOverflow()
			if s.GetOverflow() != s.GetRawValue()-s.GetEffectiveValue() || s.GetOverflow() < 0 {
				t.Errorf("%s/%s: raw %d effective %d overflow %d", ids[i], s.GetSourceId(), s.GetRawValue(), s.GetEffectiveValue(), s.GetOverflow())
			}
			// ISS-323 ruling C: only the cap row carries overflow.
			if capRow := s.GetSourceId() == "rule:stat_cap"; capRow != (s.GetOverflow() != 0) || (capRow && s.GetRawValue() != 0) {
				t.Errorf("%s/%s: raw %d overflow %d", ids[i], s.GetSourceId(), s.GetRawValue(), s.GetOverflow())
			}
			if s.GetGroup() == pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_UNSPECIFIED || s.GetCapVersion() == "" {
				t.Errorf("%s/%s: group %v cap version %q", ids[i], s.GetSourceId(), s.GetGroup(), s.GetCapVersion())
			}
			if k > 0 {
				p := d.GetSources()[k-1]
				if c := cmp.Or(cmp.Compare(p.GetGroup(), s.GetGroup()), cmp.Compare(p.GetSourceId(), s.GetSourceId())); c >= 0 {
					t.Errorf("%s: sources out of order: %v before %v", ids[i], p, s)
				}
			}
		}
		if sum != d.GetValue() || over != d.GetOverflow() {
			t.Errorf("%s: sources add up to %d (overflow %d), value %d overflow %d", ids[i], sum, over, d.GetValue(), d.GetOverflow())
		}
	}
}

func sourceOf(v *pb.AttributeDetailView, stat attr.StatID, g pb.AttributeSourceGroup) *pb.AttributeSource {
	for _, d := range v.GetAttributes() {
		if d.GetStatId() != string(stat) {
			continue
		}
		for _, s := range d.GetSources() {
			if s.GetGroup() == g {
				return s
			}
		}
	}
	return nil
}

// The request is answered at once with the request_id and the full view;
// the realm body is BASE, a worn piece EQUIPMENT under its instance ID;
// caps come in both scopes.
func TestAttrDetailRequestAnswersView(t *testing.T) {
	r := newAttrDetailRig(t)
	r.wear(1, gearPieceOf("weapon", "77", "eq_lq_wpn_qm", 1))
	got := answers(r.tick(detailReq("d1", true)), "d1")
	if len(got) != 1 || got[0].GetAttributeDetailView() == nil {
		t.Fatalf("replies %v", got)
	}
	v := got[0].GetAttributeDetailView()
	checkView(t, v, r.pl)
	if s := sourceOf(v, attr.StatHPMax, pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_BASE); s == nil || s.GetEffectiveValue() <= 0 {
		t.Fatalf("no realm body row on HP_MAX: %v", s)
	}
	if s := sourceOf(v, attr.StatAtkMin, pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_EQUIPMENT); s == nil || s.GetSourceId() != "77" {
		t.Fatalf("weapon row on ATK_MIN: %v", s)
	}
	capped := false
	for _, d := range v.GetAttributes() {
		if d.GetStatId() == string(attr.StatCritChance) {
			capped = d.PermanentCap != nil && d.CombatCap != nil && d.GetCombatCap() >= d.GetPermanentCap()
		}
	}
	if !capped {
		t.Fatal("CRIT_CHANCE lacks its permanent and combat caps")
	}
}

// Subscribed: a committed gear change and an effect each push one view with
// no request_id and the version of the same tick's AttributesSync.
// Unsubscribing is not answered and stops the pushes.
func TestAttrDetailPushesWhileSubscribed(t *testing.T) {
	r := newAttrDetailRig(t)
	if v := detailViews(r.wear(1, gearPieceOf("weapon", "77", "eq_lq_wpn_qm", 1))); len(v) != 0 {
		t.Fatalf("pushed %d views before subscribing", len(v))
	}
	r.tick(detailReq("d1", true))
	for name, step := range map[string]func() []*pb.Envelope{
		"gear": func() []*pb.Envelope { return r.wear(2) },
		"effect": func() []*pb.Envelope {
			if err := r.sc.ApplyEffect(r.now(), r.pl, r.pl, "wly_f1_slow"); err != nil {
				t.Fatal(err)
			}
			return r.tick()
		},
	} {
		envs := step()
		views, syncs := detailViews(envs), attrSyncs(envs)
		if len(views) != 1 || len(syncs) != 1 || views[0].GetRequestId() != "" {
			t.Fatalf("%s: %d views %d syncs", name, len(views), len(syncs))
		}
		if views[0].GetAttributeDetailView().GetPanelVersion() != syncs[0].GetPanelVersion() {
			t.Fatalf("%s: view version %d, sync %d", name, views[0].GetAttributeDetailView().GetPanelVersion(), syncs[0].GetPanelVersion())
		}
		checkView(t, views[0].GetAttributeDetailView(), r.pl)
	}
	if got := r.tick(detailReq("d2", false)); len(answers(got, "d2")) != 0 {
		t.Fatalf("unsubscribe answered: %v", got)
	}
	if v := detailViews(r.wear(3, gearPieceOf("weapon", "77", "eq_lq_wpn_qm", 1))); len(v) != 0 {
		t.Fatalf("pushed %d views after unsubscribing", len(v))
	}
}

// A stale panel at the request: the answer waits for the tick's
// recomputation and carries its version and the request_id.
func TestAttrDetailRequestOnStalePanel(t *testing.T) {
	r := newAttrDetailRig(t)
	r.pl.Attrs.SetAnchors(r.pl.Attrs.Anchors())
	envs := r.tick(detailReq("d1", true))
	got, syncs := answers(envs, "d1"), attrSyncs(envs)
	if len(got) != 1 || len(syncs) != 1 || len(detailViews(envs)) != 1 {
		t.Fatalf("replies %v syncs %v", got, syncs)
	}
	if got[0].GetAttributeDetailView().GetPanelVersion() != syncs[0].GetPanelVersion() {
		t.Fatal("answer and sync versions differ")
	}
	checkView(t, got[0].GetAttributeDetailView(), r.pl)
}

// Leaving the world ends the subscription: the character joins again
// unsubscribed. A map change carries it (Loadout.AttrDetail): the new map
// pushes the view after the join snapshot.
func TestAttrDetailLeaveAndMapChange(t *testing.T) {
	_, b, _ := combatKit(t)
	r := newAttrDetailRig(t)
	r.tick(detailReq("d1", true))
	st, ok := r.sc.Leave(r.now(), 9, "c9", false)
	if !ok {
		t.Fatal("leave refused")
	}
	if st.Character != 9 {
		t.Fatalf("state %+v", st)
	}
	an, _ := realm.Anchors(b.Realm.Params, 1)
	arrive := func(lo entity.Loadout, reason pb.SnapshotReason) *entity.Entity {
		j, err := r.sc.Join(r.now(), scene.Arrival{Character: 9, Conn: "c9", Anchors: an, Reason: reason,
			Realm:   attrs.Realm{Params: b.Realm.Params, Node: 1, Class: "qmj", Base: formalCombat.base},
			Loadout: lo, Spawn: mapdata.Spot{Center: geom.Pt{X: start, Y: start}}})
		if err != nil {
			t.Fatal(err)
		}
		return j.Entity
	}
	r.pl = arrive(entity.Loadout{Class: "qmj", Node: 1}, 0)
	r.tick()
	if v := detailViews(r.wear(5, gearPieceOf("weapon", "77", "eq_lq_wpn_qm", 1))); len(v) != 0 {
		t.Fatalf("pushed %d views after leaving and joining again", len(v))
	}
	if _, ok := r.sc.Leave(r.now(), 9, "c9", false); !ok {
		t.Fatal("second leave refused")
	}
	r.pl = arrive(entity.Loadout{Class: "qmj", Node: 1, AttrDetail: true}, pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE)
	views := detailViews(r.tick())
	if len(views) != 1 || views[0].GetRequestId() != "" {
		t.Fatalf("map change pushed %d views", len(views))
	}
	checkView(t, views[0].GetAttributeDetailView(), r.pl)
	if v := detailViews(r.wear(6)); len(v) != 1 {
		t.Fatalf("subscription not carried: %d views", len(v))
	}
}

// Not in the map: a subscribe is answered WORLD_NOT_IN_MAP like any query;
// an unsubscribe is not answered.
func TestAttrDetailNotInMap(t *testing.T) {
	r := newAttrDetailRig(t)
	if _, ok := r.sc.Leave(r.now(), 9, "c9", false); !ok {
		t.Fatal("leave refused")
	}
	wantError(t, r.tick(detailReq("d1", true)), "d1", pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP)
	if got := answers(r.tick(detailReq("d2", false)), "d2"); len(got) != 0 {
		t.Fatalf("unsubscribe answered: %v", got)
	}
}

type wantRow struct {
	id            string
	raw, eff, ovf int64
}

// viewRows aggregates in with p and returns stat's view rows as
// (source_id, raw, effective, overflow); unowned sources are OTHER.
func viewRows(t *testing.T, p attr.Params, in []attr.Source, stat attr.StatID) []wantRow {
	t.Helper()
	got, err := attr.Aggregate(p, attr.LayerCombat, in, attr.Context{Attribute: true})
	if err != nil {
		t.Fatal(err)
	}
	var out []wantRow
	for _, r := range scene.DetailRowsForTest(stat, got.Panel.Stats[stat], attrs.Detail{Panel: got.Panel}) {
		if r.GetGroup() != pb.AttributeSourceGroup_ATTRIBUTE_SOURCE_GROUP_OTHER {
			t.Fatalf("%s: group %v", r.GetSourceId(), r.GetGroup())
		}
		out = append(out, wantRow{r.GetSourceId(), r.GetRawValue(), r.GetEffectiveValue(), r.GetOverflow()})
	}
	return out
}

func fixedSrc(id string, stat attr.StatID, raw int64) attr.Source {
	return attr.Source{ID: attr.SourceID(id), Group: "flat", Stat: stat, Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: raw}
}

// ISS-323 ruling C (总指挥 2026-12-26): source rows show their original
// contribution with no overflow; the cap cut is one OTHER row
// rule:stat_cap (raw 0, effective −N, overflow N), absent without a cut;
// the floor and attack-interval rows stay, after the cap.
func TestAttrDetailCapRow(t *testing.T) {
	p := attr.Params{FormulaVersion: "f", CapVersion: "c", AuthorisedMultipliers: []attr.Group{"m1"}}
	example := []attr.Source{
		fixedSrc("base", attr.StatHPMax, 100), fixedSrc("weapon", attr.StatHPMax, 40),
		{ID: "pct", Group: "pct", Stat: attr.StatHPMax, Kind: attr.KindRatio, Layer: attr.LayerPermanent, Raw: 2000},
		{ID: "zone", Group: "m1", Stat: attr.StatHPMax, Kind: attr.KindIndependentMultiplier, Layer: attr.LayerPermanent, Raw: 1000},
	}
	capped := p
	capped.Caps = []attr.StatCap{{Stat: attr.StatHPMax, Basis: attr.CapAbsolute, Permanent: 180, Combat: 180}}
	crit := p
	crit.Caps = []attr.StatCap{{Stat: attr.StatCritMult, Basis: attr.CapAbsolute, Permanent: 15000, Combat: 15000, Min: 20000}}
	atk := p
	atk.AttackSpread = 1000
	atk.Caps = []attr.StatCap{{Stat: attr.StatAtkAverage, Basis: attr.CapAbsolute, Permanent: 150, Combat: 150}}
	weapon := []attr.Source{fixedSrc("w", attr.StatAtkAverage, 200)}
	cases := []struct {
		name string
		p    attr.Params
		in   []attr.Source
		stat attr.StatID
		want []wantRow
	}{
		{"worked example", capped, example, attr.StatHPMax, []wantRow{
			{"base", 100, 100, 0}, {"pct", 28, 28, 0}, {"rule:stat_cap", 0, -4, 4}, {"weapon", 40, 40, 0}, {"zone", 16, 16, 0}}},
		{"no cut", p, example, attr.StatHPMax, []wantRow{
			{"base", 100, 100, 0}, {"pct", 28, 28, 0}, {"weapon", 40, 40, 0}, {"zone", 16, 16, 0}}},
		{"cap then floor", crit, []attr.Source{fixedSrc("w", attr.StatCritMult, 18000)}, attr.StatCritMult, []wantRow{
			{"rule:stat_cap", 0, -3000, 3000}, {"rule:stat_floor", 5000, 5000, 0}, {"w", 18000, 18000, 0}}},
		{"attack min", atk, weapon, attr.StatAtkMin, []wantRow{
			{"rule:attack_spread", -15, -15, 0}, {"rule:stat_cap", 0, -50, 50}, {"w", 200, 200, 0}}},
		{"attack max", atk, weapon, attr.StatAtkMax, []wantRow{
			{"rule:attack_spread", 15, 15, 0}, {"rule:stat_cap", 0, -50, 50}, {"w", 200, 200, 0}}},
	}
	for _, c := range cases {
		if got := viewRows(t, c.p, c.in, c.stat); !slices.Equal(got, c.want) {
			t.Errorf("%s: rows %v, want %v", c.name, got, c.want)
		}
	}
}
