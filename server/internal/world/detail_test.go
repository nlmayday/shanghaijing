package world

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Settlement details, attribute sources and who may see them (P1-A20,
// TR-14, TR-15, rule D2, 02_requirements/05 §10.5).

// rangeFight is a range of gmA with character 701 inside, every skill
// unlocked, 御剑冲 and 破军斩 equipped, and a still dummy 1 m east of it.
type rangeFight struct {
	h     *harness
	id    string
	dummy uint64
	seq   uint32
}

func newRangeFight(t *testing.T) *rangeFight {
	t.Helper()
	h := newRangeHarness(t)
	f := &rangeFight{h: h, id: h.mustRange(gmA)}
	if _, err := h.teleport(gmA, char, f.id, inRng); err != nil {
		t.Fatal(err)
	}
	f.dummy = f.placeDummy(t, 1000)
	if _, err := await(h, func() (*pb.UnlockSkillsResponse, error) {
		return h.s.UnlockSkills(context.Background(), gmA, &pb.UnlockSkillsRequest{Target: charTarget(char), UnlockAll: true})
	}); err != nil {
		t.Fatal(err)
	}
	h.onInstance(f.id, func(tk zone.Tick, sc *scene.Scene) {
		e, _ := sc.Entities().ByCharacter(char)
		if code := sc.Equip(tk, e, []build.SkillID{"qmj_a2", "qmj_a3"}); code != 0 {
			t.Fatalf("equip: %v", code)
		}
	})
	return f
}

func (f *rangeFight) placeDummy(t *testing.T, dx int32) uint64 {
	t.Helper()
	d, err := await(f.h, func() (*pb.PlaceDummyResponse, error) {
		return f.h.s.PlaceDummy(context.Background(), gmA, &pb.PlaceDummyRequest{MapInstanceId: f.id,
			Position: &pb.Vec2{XMm: inRng.GetXMm() + dx, YMm: inRng.GetYMm()}, HpMax: 5_000_000, Defense: 40})
	})
	if err != nil {
		t.Fatal(err)
	}
	return d.GetEntityId()
}

// cast submits skill at the dummy and runs ticks.
func (f *rangeFight) cast(t *testing.T, skill string, ticks int) {
	t.Helper()
	f.seq++
	env := &pb.Envelope{RequestId: "s", Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
		CastSeq: f.seq, SkillId: skill, TargetEntityId: f.dummy, Facing: &pb.Direction{}}}}
	if err := f.h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: env}); err != nil {
		t.Fatal(err)
	}
	f.h.steps(ticks)
}

func (f *rangeFight) details(t *testing.T, by port.GMCaller, after uint64) (*pb.GetSettlementDetailsResponse, error) {
	t.Helper()
	return await(f.h, func() (*pb.GetSettlementDetailsResponse, error) {
		return f.h.s.GetSettlementDetails(context.Background(), by, &pb.GetSettlementDetailsRequest{MapInstanceId: f.id, AfterSettlementId: after})
	})
}

// restore folds a detail's terms (value = previous × factor + add).
func restore(d *pb.SettlementDetail) float64 {
	v := 0.0
	for _, tm := range d.GetTerms() {
		v = v*tm.GetFactor() + tm.GetAdd()
	}
	return v
}

// Every damage and shield settlement in a range has its steps, both panel
// versions, the formula version, the config hash and the seed, and its
// terms multiplied and added in order restore the final value.
func TestSettlementDetailTerms(t *testing.T) {
	f := newRangeFight(t)
	f.cast(t, "qmj_a0", 20)
	f.cast(t, "qmj_a3", 20)
	f.cast(t, "qmj_a2", 20)
	res, err := f.details(t, gmA, 0)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[pb.SettlementKind]int{}
	var last uint64
	for _, d := range res.GetDetails() {
		kinds[d.GetKind()]++
		if d.GetSettlementId() <= last {
			t.Errorf("settlement IDs not ascending: %d after %d", d.GetSettlementId(), last)
		}
		last = d.GetSettlementId()
		if d.GetFormulaVersion() == "" || d.GetConfigHash() == "" || d.GetSourcePanelVersion() == 0 || d.GetTargetPanelVersion() == 0 {
			t.Errorf("settlement %d lacks versions: %+v", d.GetSettlementId(), d)
		}
		if d.GetKind() != pb.SettlementKind_SETTLEMENT_KIND_SHIELD && (d.GetRngEventId() == 0 || d.GetRngEventId() != d.GetRootEventId() || d.GetHitSeq() == 0) {
			t.Errorf("settlement %d seed: rng event %d root %d hit %d", d.GetSettlementId(), d.GetRngEventId(), d.GetRootEventId(), d.GetHitSeq())
		}
		if got := restore(d); got != float64(d.GetFinal()) || len(d.GetTerms()) < 3 {
			t.Errorf("settlement %d (%v): terms restore %v, final %d", d.GetSettlementId(), d.GetKind(), got, d.GetFinal())
		}
		if d.GetKind() == pb.SettlementKind_SETTLEMENT_KIND_DAMAGE && d.GetFinal() < d.GetHpDamage()+d.GetShieldAbsorbed() {
			t.Errorf("settlement %d: final %d below applied %d+%d", d.GetSettlementId(), d.GetFinal(), d.GetHpDamage(), d.GetShieldAbsorbed())
		}
		if d.GetForced() || !d.GetTestMarked() {
			t.Errorf("settlement %d forced %v test mark %v", d.GetSettlementId(), d.GetForced(), d.GetTestMarked())
		}
	}
	if kinds[pb.SettlementKind_SETTLEMENT_KIND_DAMAGE] < 2 || kinds[pb.SettlementKind_SETTLEMENT_KIND_SHIELD] != 1 {
		t.Fatalf("settlement kinds %v", kinds)
	}
	more, err := f.details(t, gmA, last)
	if err != nil || len(more.GetDetails()) != 0 || more.GetLatestSettlementId() != last {
		t.Fatalf("after %d: %v %v", last, more, err)
	}
}

// For every stat of a panel the source rows add up to the effective value
// plus the overflow: a GM override past the crit cap shows its cut part,
// on the permanent and on the combat layer; a dummy's panel too.
func TestAttributeSourcesAddUp(t *testing.T) {
	f := newRangeFight(t)
	if _, err := await(f.h, func() (*pb.SetAttributesResponse, error) {
		return f.h.s.SetAttributes(context.Background(), gmA, &pb.SetAttributesRequest{Target: charTarget(char),
			Overrides: []*pb.StatEntry{{StatId: string(attr.StatCritChance), Value: 9_000}}})
	}); err != nil {
		t.Fatal(err)
	}
	f.h.steps(2)
	targets := []*pb.GmTarget{charTarget(char), {Target: &pb.GmTarget_Entity{Entity: &pb.GmEntityInInstance{MapInstanceId: f.id, EntityId: f.dummy}}}}
	for _, tg := range targets {
		for _, layer := range []pb.AttributeLayer{pb.AttributeLayer_ATTRIBUTE_LAYER_PERMANENT, pb.AttributeLayer_ATTRIBUTE_LAYER_COMBAT} {
			res, err := await(f.h, func() (*pb.GetAttributeSourcesResponse, error) {
				return f.h.s.GetAttributeSources(context.Background(), gmA, &pb.GetAttributeSourcesRequest{Target: tg, Layer: layer})
			})
			if err != nil {
				t.Fatal(err)
			}
			checkSources(t, res, layer)
		}
	}
	res, _ := await(f.h, func() (*pb.GetAttributeSourcesResponse, error) {
		return f.h.s.GetAttributeSources(context.Background(), gmA, &pb.GetAttributeSourcesRequest{Target: charTarget(char)})
	})
	crit := statLine(res, attr.StatCritChance)
	if crit == nil || crit.GetOverflow() <= 0 || crit.GetPermanentValue() != crit.GetPermanentCap() {
		t.Fatalf("crit past its cap: %+v", crit)
	}
	var stats [attr.NumStats]int64
	f.h.onInstance(f.id, func(_ zone.Tick, sc *scene.Scene) {
		e, _ := sc.Entities().ByCharacter(char)
		stats = e.Stats.Values
	})
	comb, _ := await(f.h, func() (*pb.GetAttributeSourcesResponse, error) {
		return f.h.s.GetAttributeSources(context.Background(), gmA, &pb.GetAttributeSourcesRequest{Target: charTarget(char),
			Layer: pb.AttributeLayer_ATTRIBUTE_LAYER_COMBAT})
	})
	for i, id := range attr.AllStats() {
		if l := statLine(comb, id); l == nil || l.GetCombatValue() != stats[i] {
			t.Errorf("%s: combat layer %v, panel %d", id, l, stats[i])
		}
	}
}

func statLine(res *pb.GetAttributeSourcesResponse, id attr.StatID) *pb.StatLine {
	for _, l := range res.GetStats() {
		if l.GetStatId() == string(id) {
			return l
		}
	}
	return nil
}

// checkSources: every stat's active flat source rows add up to the
// uncapped total, which is the effective value plus the overflow (attack
// min and max are shaped from the average and are not a plain sum).
func checkSources(t *testing.T, res *pb.GetAttributeSourcesResponse, layer pb.AttributeLayer) {
	t.Helper()
	if len(res.GetStats()) != attr.NumStats || res.GetPanelVersion() == 0 || res.GetCapVersion() == "" {
		t.Fatalf("%v: %d stats, panel %d, cap version %q", layer, len(res.GetStats()), res.GetPanelVersion(), res.GetCapVersion())
	}
	for _, l := range res.GetStats() {
		id := attr.StatID(l.GetStatId())
		raw, value, sum, flat := l.GetRawPermanent(), l.GetPermanentValue(), int64(0), true
		if layer == pb.AttributeLayer_ATTRIBUTE_LAYER_COMBAT {
			raw, value = l.GetRawCombat(), l.GetCombatValue()
		}
		for _, s := range l.GetSources() {
			if s.GetIsOverflowRow() {
				continue
			}
			sum += s.GetRawValue()
			flat = flat && s.GetKind() == pb.AttributeValueKind_ATTRIBUTE_VALUE_KIND_FLAT
		}
		if id == attr.StatAtkMin || id == attr.StatAtkMax || !flat {
			continue
		}
		if sum != raw || raw != value+l.GetOverflow() && value != 0 {
			t.Errorf("%v %s: sources %d, raw %d, value %d + overflow %d", layer, id, sum, raw, value, l.GetOverflow())
		}
	}
}

// Details go to GM sessions only: players' frames never carry them, a
// caller without a GM session and another session are refused, an open
// map has no settlement detail query.
func TestDetailOnlyForGMSessions(t *testing.T) {
	f := newRangeFight(t)
	f.h.dl.take("c1")
	f.cast(t, "qmj_a0", 20)
	dealt := 0
	for _, env := range f.h.dl.take("c1") {
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if ev.GetDamageDealt() != nil {
				dealt++
			}
		}
		js, err := protojson.Marshal(env)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"terms", "steps", "formulaVersion", "configHash", "rngEventId", "seed", "attackSample", "sourcePanelVersion"} {
			if strings.Contains(string(js), "\""+key) {
				t.Fatalf("player frame carries %s: %s", key, js)
			}
		}
	}
	if dealt == 0 {
		t.Fatal("the player saw no damage at all")
	}
	if _, err := f.details(t, port.GMCaller{}, 0); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("no GM session: %v", err)
	}
	if _, err := f.details(t, gmB, 0); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("other session: %v", err)
	}
	if _, err := await(f.h, func() (*pb.GetSettlementDetailsResponse, error) {
		return f.h.s.GetSettlementDetails(context.Background(), gmA, &pb.GetSettlementDetailsRequest{MapInstanceId: "w01#1"})
	}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_RANGE_ONLY {
		t.Fatalf("open map: %v", err)
	}
	if err := f.h.s.SubscribeCombatLog(context.Background(), port.GMCaller{}, &pb.SubscribeCombatLogRequest{MapInstanceId: "w01#1"},
		func(*pb.SubscribeCombatLogResponse) error { return nil }); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("combat log without a GM session: %v", err)
	}
	if err := f.h.s.SubscribeCombatEvents(context.Background(), gmB, &pb.SubscribeCombatEventsRequest{MapInstanceId: f.id},
		func(*pb.SubscribeCombatEventsResponse) error { return nil }); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("events of another session's range: %v", err)
	}
	if _, err := await(f.h, func() (*pb.GetAttributeSourcesResponse, error) {
		return f.h.s.GetAttributeSources(context.Background(), port.GMCaller{}, &pb.GetAttributeSourcesRequest{Target: charTarget(char)})
	}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("attribute sources without a GM session: %v", err)
	}
}
