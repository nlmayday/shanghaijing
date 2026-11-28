package bind

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/pk"
)

// 12 §8: the eight PK caves are pk/caves rows (tier and region realm only);
// the minimum qualifying soul grade and the drop rate come from
// risk_collateral_rules and PK-SCENE-RULES-V1, never from the cave row.
func TestPKCavesBindFromFormalConfig(t *testing.T) {
	b := Bind(formalSnapshot(t))
	if err := b.Err(PK); err != nil {
		t.Fatalf("pk: %v", err)
	}
	want := []pk.CaveRule{
		{Cave: "cave_qingqiu_moon", Tier: "HUANG", Realm: "lianqi", MinGrade: "fan", Drop: 500},
		{Cave: "cave_heishui_marsh", Tier: "HUANG", Realm: "zhuji", MinGrade: "fan", Drop: 500},
		{Cave: "cave_xuanshe", Tier: "XUAN", Realm: "zhuji", MinGrade: "ling", Drop: 1000},
		{Cave: "cave_chiyan_rift", Tier: "XUAN", Realm: "jindan", MinGrade: "ling", Drop: 1000},
		{Cave: "cave_kuilei", Tier: "DI", Realm: "jindan", MinGrade: "bao", Drop: 1500},
		{Cave: "cave_rongxin", Tier: "DI", Realm: "yuanying", MinGrade: "bao", Drop: 1500},
		{Cave: "cave_yunxu", Tier: "TIAN", Realm: "huashen", MinGrade: "xian", Drop: 2500},
		{Cave: "cave_hangong", Tier: "TIAN", Realm: "huashen", MinGrade: "xian", Drop: 2500},
	}
	got := b.PK.Params.Caves
	if len(got) != len(want) {
		t.Fatalf("caves %+v, want %d", got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("cave %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if err := b.PK.Params.Validate(); err != nil {
		t.Fatal(err)
	}
}
