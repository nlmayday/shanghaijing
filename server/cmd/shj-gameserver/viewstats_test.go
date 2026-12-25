package main

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// statSources is a worn piece given by its display stats: every entry one
// fixed permanent source, the provider keyed by the weapon slot as the
// world's equipment provider is.
type statSources []*pb.StatEntry

func (s statSources) ProviderKey() attr.ProviderKey {
	return attr.ProviderKey{Kind: attr.ProviderEquipment, ID: "weapon"}
}

func (s statSources) AppendSources(dst []attr.Source) ([]attr.Source, error) {
	for _, e := range s {
		dst = append(dst, attr.Source{ID: attr.SourceID("display." + e.GetStatId()), Group: item.SourceGroupBase,
			Stat: attr.StatID(e.GetStatId()), Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: e.GetValue()})
	}
	return dst, nil
}

// starterFixture is the formal qmj starter weapon (QR-E 月痕青锋) as the asset
// view carries it, its base share, and the catalog the server decorates with.
type starterFixture struct {
	b       bind.Bundle
	kit     bind.StarterClass
	inst    build.EquipmentInstance
	view    *pb.ItemInstanceView
	catalog inventory.Catalog
}

func starterFor(t *testing.T) starterFixture {
	t.Helper()
	p := formalPrepared(t, account.EnvDev)
	b := bind.Bind(p.snap)
	if !b.Item.OK() {
		t.Fatal(b.Item.Err)
	}
	kits, err := bind.BindStarter(starterPointed{p.snap}, b.Item.Params)
	if err != nil {
		t.Fatal(err)
	}
	kit := kits["qmj"]
	res, err := item.GenerateTutorial(b.Item.Params, item.TutorialRequest{GenEventID: 7, Template: kit.Template,
		Node: kit.Gen.Node, Grade: kit.Gen.Grade, Aptitude: kit.Gen.Aptitude, AffixCount: kit.Gen.AffixCount,
		AffixTier: kit.Gen.AffixTier, Qualified: kit.Qualified, Entitlement: kit.Bundle}, contract.PlatformStreams{})
	if err != nil {
		t.Fatal(err)
	}
	inst := res.Instance
	inv, err := inventory.BindRules(p.snap)
	if err != nil {
		t.Fatal(err)
	}
	c, err := inventory.BindCatalog(p.snap, inv)
	if err != nil {
		t.Fatal(err)
	}
	v := &pb.ItemInstanceView{InstanceId: "77", TemplateId: string(inst.TemplateID), ItemLevel: uint32(inst.ItemLevel),
		Node: uint32(inst.Node), SlotId: string(inst.Slot), QualityId: string(inst.Grade),
		AptitudeMicro: int64(inst.Aptitude) * 100, EnhanceLevel: uint32(inst.EnhanceLevel)}
	for _, a := range inst.Affixes {
		v.Affixes = append(v.Affixes, &pb.ItemAffix{AffixId: string(a.AffixID), Tier: int32(a.Tier), Value: a.Value})
	}
	return starterFixture{b: b, kit: kit, inst: inst, view: v, catalog: c.WithItems(b.Item.Params)}
}

func gearPieceOf(inst build.EquipmentInstance) port.GearPiece {
	return port.GearPiece{EquipSlot: "weapon", InstanceID: "77", Input: inst}
}

// panelATK is the qmj character's attack interval at the starter node with
// the given weapon provider (nil: bare), aggregated by world/attrs.
func (f starterFixture) panelATK(t *testing.T, weapon attr.SourceProvider) (int64, int64) {
	t.Helper()
	base, err := attrs.BaseFrom(formalPrepared(t, account.EnvDev).snap, f.b)
	if err != nil {
		t.Fatal(err)
	}
	an, err := realm.Anchors(f.b.Realm.Params, f.kit.Gen.Node)
	if err != nil {
		t.Fatal(err)
	}
	ag, err := attrs.New(f.b.Attr.Params)
	if err != nil {
		t.Fatal(err)
	}
	e := &entity.Entity{Kind: entity.Player, Alive: true}
	e.Attrs.SetAnchors(an)
	e.Attrs.Put(attrs.Realm{Params: f.b.Realm.Params, Node: f.kit.Gen.Node, Class: "qmj", Base: base})
	if weapon != nil {
		e.Attrs.Put(weapon)
	}
	if _, err := ag.Refresh(e); err != nil {
		t.Fatal(err)
	}
	lo, _ := e.Stats.Get(attr.StatAtkMin)
	hi, _ := e.Stats.Get(attr.StatAtkMax)
	return lo, hi
}

// 总指挥验收（2026-12-15）：QR-E 起手武器月痕青锋的 display_stats，按“面板 = 裸面板 + 这把武器的 sources”
// 由 world/attrs 聚合，攻击区间落在 42–52；并且与世界侧装备提供者（rules/item 从生成输入现算）给出的面板完全相同。
func TestStarterWeaponDisplayStatsGiveTheAttackRange(t *testing.T) {
	f := starterFor(t)
	shares := func(_ context.Context, ids []int64) (map[int64]int64, error) {
		return map[int64]int64{77: int64(f.inst.BaseShare)}, nil
	}
	v := &pb.AssetViewSync{Items: []*pb.ItemInstanceView{f.view}}
	decorator(f.catalog, log.Discard(), shares)(v)
	stats := v.GetItems()[0].GetDisplayStats()
	if len(stats) == 0 {
		t.Fatal("starter weapon has no display stats")
	}
	lo, hi := f.panelATK(t, statSources(stats))
	if lo < 42 || hi > 52 || lo > hi {
		t.Errorf("panel ATK %d–%d with the starter weapon's display stats, want within 42–52", lo, hi)
	}
	wlo, whi := f.panelATK(t, attrs.Equipment{Params: f.b.Item.Params, Piece: gearPieceOf(f.inst)})
	if lo != wlo || hi != whi {
		t.Errorf("display stats panel %d–%d, world equipment provider %d–%d", lo, hi, wlo, whi)
	}
	blo, bhi := f.panelATK(t, nil)
	t.Logf("qmj node %d ATK bare %d–%d, with starter weapon %d–%d; display stats %v", f.kit.Gen.Node, blo, bhi, lo, hi, stats)

	// base_share 读不到的装备不填展示属性（不按名义份额猜），其余装饰照常。
	w := &pb.AssetViewSync{Items: []*pb.ItemInstanceView{{InstanceId: "77", TemplateId: f.view.GetTemplateId(),
		ItemLevel: f.view.GetItemLevel(), QualityId: f.view.GetQualityId(), AptitudeMicro: f.view.GetAptitudeMicro()}}}
	none := func(context.Context, []int64) (map[int64]int64, error) { return map[int64]int64{}, nil }
	decorator(f.catalog, log.Discard(), none)(w)
	if s := w.GetItems()[0].GetDisplayStats(); len(s) != 0 {
		t.Errorf("stats without a base share: %v", s)
	}
	if w.GetItems()[0].GetNameKey() == "" {
		t.Error("the rest of the decoration was skipped")
	}
}

// starterPointed points every class back at the interim starter bundle
// (ISS-305①), which the formal data withdrew once the forced tutorial went
// live (2026-12-25); the bundle still holds the same QR-E weapon that
// tutorial step 3 delivers, so the weapon these tests need is unchanged.
type starterPointed struct{ bind.Source }

func (s starterPointed) ActiveRows(table string) []map[string]any {
	rows := s.Source.ActiveRows(table)
	if table != "class/classes" {
		return rows
	}
	out := make([]map[string]any, len(rows))
	for i, r := range rows {
		c := make(map[string]any, len(r))
		for k, v := range r {
			c[k] = v
		}
		c["starting_bundle_id"] = "bundle_starter_qr_e"
		out[i] = c
	}
	return out
}
