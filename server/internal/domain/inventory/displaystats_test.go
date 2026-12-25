package inventory_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// starterWeapon generates the qmj starter weapon (QR-E, 月痕青锋) of the
// formal configuration through rules/item, as the starter grant does.
func starterWeapon(t *testing.T) (item.Params, build.EquipmentInstance) {
	t.Helper()
	snap := formalSnapshot(t)
	b := bind.Bind(snap)
	if !b.Item.OK() {
		t.Fatal(b.Item.Err)
	}
	kits, err := bind.BindStarter(starterPointed{snap}, b.Item.Params)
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
	return b.Item.Params, res.Instance
}

// viewOf is the instance as the asset view carries it (assetview: the
// player-visible inputs, no base_share).
func viewOf(id string, inst build.EquipmentInstance) *pb.ItemInstanceView {
	v := &pb.ItemInstanceView{InstanceId: id, TemplateId: string(inst.TemplateID), ItemLevel: uint32(inst.ItemLevel),
		Node: uint32(inst.Node), SlotId: string(inst.Slot), QualityId: string(inst.Grade),
		AptitudeMicro: int64(inst.Aptitude) * 100, SetId: string(inst.SetID), UniqueId: string(inst.UniqueID),
		EnhanceLevel: uint32(inst.EnhanceLevel)}
	for _, a := range inst.Affixes {
		v.Affixes = append(v.Affixes, &pb.ItemAffix{AffixId: string(a.AffixID), Tier: int32(a.Tier), Value: a.Value})
	}
	return v
}

// expectedStats sums rules/item's sources of inst by stat (no enhancement
// bonus in P2, as the world's equipment provider).
func expectedStats(t *testing.T, p item.Params, inst build.EquipmentInstance) map[string]int64 {
	t.Helper()
	src, err := item.InstanceSources(p, inst, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, s := range src {
		out[string(s.Stat)] += s.Raw
	}
	return out
}

func statsOf(v *pb.ItemInstanceView) map[string]int64 {
	out := map[string]int64{}
	for _, s := range v.GetDisplayStats() {
		out[s.GetStatId()] += s.GetValue()
	}
	return out
}

// display_stats 是 rules/item.InstanceSources 按属性合计的结果（基础属性与词条；P2 无强化加成），视图层不另算；
// 攻击以 ATK_AVG 给出。base_share 取 BaseShares 读出的值，不在视图里。
func TestFillDisplayStatsFromRules(t *testing.T) {
	p, inst := starterWeapon(t)
	if inst.BaseShare == 0 {
		t.Fatal("starter weapon has no base share; the test would not tell a missing share")
	}
	c := formalCatalog(t).WithItems(p)
	v := &pb.AssetViewSync{Items: []*pb.ItemInstanceView{viewOf("1", inst), viewOf("2", inst)},
		Stacks: []*pb.StackView{{StackId: "3", TemplateId: "mat_ref_lq"}}}
	if err := c.FillDisplayStats(v, map[string]int64{"1": int64(inst.BaseShare)}); err != nil {
		t.Fatal(err)
	}
	want := expectedStats(t, p, inst)
	got := statsOf(v.GetItems()[0])
	if len(got) != len(want) {
		t.Errorf("display stats %v, want %v", got, want)
	}
	for stat, n := range want {
		if got[stat] != n {
			t.Errorf("%s = %d, want %d (rules/item)", stat, got[stat], n)
		}
	}
	if got[string(attr.StatAtkAverage)] <= 0 {
		t.Errorf("weapon ATK_AVG %d, want > 0", got[string(attr.StatAtkAverage)])
	}
	// 没有读到 base_share 的实例不猜（不按名义份额算），不填。
	if s := v.GetItems()[1].GetDisplayStats(); len(s) != 0 {
		t.Errorf("instance without a base share got stats %v", s)
	}
}

// 总指挥 2026-12-16：底材与词条分开给。base_stats 是 rules/item 的底材来源（基础属性组）按属性合计；
// 每条词条带 stat_id（数值仍是 value），底材加各词条按属性相加等于 display_stats。
func TestFillDisplayStatsSplitsBaseAndAffixes(t *testing.T) {
	p, inst := starterWeapon(t)
	if len(inst.Affixes) == 0 {
		t.Fatal("starter weapon has no affixes; the test would not tell the split")
	}
	c := formalCatalog(t).WithItems(p)
	v := &pb.AssetViewSync{Items: []*pb.ItemInstanceView{viewOf("1", inst)}}
	if err := c.FillDisplayStats(v, map[string]int64{"1": int64(inst.BaseShare)}); err != nil {
		t.Fatal(err)
	}
	it := v.GetItems()[0]
	src, err := item.InstanceSources(p, inst, 0)
	if err != nil {
		t.Fatal(err)
	}
	wantBase := map[string]int64{}
	var wantAffixStats []string
	for _, s := range src {
		switch s.Group {
		case item.SourceGroupBase:
			wantBase[string(s.Stat)] += s.Raw
		case item.SourceGroupAffix:
			wantAffixStats = append(wantAffixStats, string(s.Stat))
		}
	}
	gotBase := map[string]int64{}
	for _, s := range it.GetBaseStats() {
		gotBase[s.GetStatId()] += s.GetValue()
	}
	if len(gotBase) == 0 || len(gotBase) != len(wantBase) {
		t.Fatalf("base stats %v, want %v", gotBase, wantBase)
	}
	for stat, n := range wantBase {
		if gotBase[stat] != n {
			t.Errorf("base %s = %d, want %d", stat, gotBase[stat], n)
		}
	}
	sum := map[string]int64{}
	for k, n := range gotBase {
		sum[k] += n
	}
	for i, a := range it.GetAffixes() {
		if i >= len(wantAffixStats) || a.GetStatId() != wantAffixStats[i] {
			t.Errorf("affix %d (%s) stat %q, want %v", i, a.GetAffixId(), a.GetStatId(), wantAffixStats)
		}
		sum[a.GetStatId()] += a.GetValue()
	}
	total := statsOf(it)
	if len(sum) != len(total) {
		t.Errorf("base + affixes %v, display_stats %v", sum, total)
	}
	for stat, n := range total {
		if sum[stat] != n {
			t.Errorf("%s: base + affixes %d, display_stats %d", stat, sum[stat], n)
		}
	}
}

// display_stats 按属性 ID 排序，同一件装备每次结果相同。
func TestFillDisplayStatsSorted(t *testing.T) {
	p, inst := starterWeapon(t)
	c := formalCatalog(t).WithItems(p)
	v := &pb.AssetViewSync{Items: []*pb.ItemInstanceView{viewOf("1", inst)}}
	if err := c.FillDisplayStats(v, map[string]int64{"1": int64(inst.BaseShare)}); err != nil {
		t.Fatal(err)
	}
	s := v.GetItems()[0].GetDisplayStats()
	if len(s) == 0 {
		t.Fatal("no display stats")
	}
	for i := 1; i < len(s); i++ {
		if s[i-1].GetStatId() >= s[i].GetStatId() {
			t.Errorf("stats not sorted: %v", s)
		}
	}
}

// 生成输入读不懂的装备报错给调用方记日志，其余装备照常填。
func TestFillDisplayStatsBadPieceReported(t *testing.T) {
	p, inst := starterWeapon(t)
	c := formalCatalog(t).WithItems(p)
	bad := viewOf("2", inst)
	bad.ItemLevel = 999
	v := &pb.AssetViewSync{Items: []*pb.ItemInstanceView{bad, viewOf("1", inst)}}
	shares := map[string]int64{"1": int64(inst.BaseShare), "2": int64(inst.BaseShare)}
	if err := c.FillDisplayStats(v, shares); err == nil {
		t.Error("unreadable piece reported no error")
	}
	if len(v.GetItems()[1].GetDisplayStats()) == 0 {
		t.Error("the good piece got no stats")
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
