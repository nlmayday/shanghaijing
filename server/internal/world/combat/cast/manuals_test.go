package cast_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
)

// P2-A09b 功法页: a class's manuals in configuration order (skill/manuals
// rows of the class) with their passives and each passive's numbers from
// its skill/effects row; the slots' unlock nodes are the bar rules' own.
func TestBookManualsOfClass(t *testing.T) {
	bk := book(t)
	ms := bk.Manuals("qmj")
	if len(ms) != 2 || ms[0].GetManualId() != "qmj_sha" || ms[1].GetManualId() != "qmj_qing" {
		t.Fatalf("qmj manuals %v", ms)
	}
	sha := ms[0]
	if sha.GetNameKey() != "loc.manual.qmj_sha.name" || sha.GetIconId() != "SKL_QMJSHA_DEFAULT_ICON_V001" ||
		sha.GetShallowSkillId() != "qmj_s1" || sha.GetFinisherSkillId() != "qmj_s2" {
		t.Fatalf("qmj_sha %v", sha)
	}
	var realms []string
	for _, n := range sha.GetPassiveNodes() {
		realms = append(realms, n.GetRealmId())
	}
	if !slices.Equal(realms, []string{"lianqi", "zhuji", "jindan", "yuanying", "huashen"}) {
		t.Fatalf("qmj_sha passive realms %v", realms)
	}
	if bk.Manuals("nope") != nil {
		t.Error("an unknown class has manuals")
	}
	if got := bk.SlotUnlockNodes(); !slices.Equal(got, []uint32{1, 2, 3}) {
		t.Errorf("slot unlock nodes %v", got)
	}
	want := map[string]bool{}
	for _, r := range formal.snap.ActiveRows("skill/manuals") {
		if r["class_id"] == "qmj" {
			want[r["manual_id"].(string)] = true
		}
	}
	if len(want) != len(ms) {
		t.Errorf("config lists %d qmj manuals, got %d", len(want), len(ms))
	}
}

// Every passive of every class carries its effects row's values, in the
// order of effect_ids; a pvp_self_effect_scale_ref resolves to the
// parameter.
func TestBookPassiveEffectsFromConfig(t *testing.T) {
	bk := book(t)
	rows := map[string]map[string]any{}
	for _, r := range formal.snap.ActiveRows("skill/effects") {
		rows[r["id"].(string)] = r
	}
	res := bind.Resolver{Src: formal.snap}
	seen := 0
	for _, cl := range formal.snap.ActiveRows("class/classes") {
		for _, m := range bk.Manuals(build.ClassID(cl["class_id"].(string))) {
			for _, n := range m.GetPassiveNodes() {
				if len(n.GetEffects()) != len(n.GetEffectIds()) || len(n.GetEffects()) == 0 {
					t.Fatalf("%s %s: effects %v ids %v", m.GetManualId(), n.GetRealmId(), n.GetEffects(), n.GetEffectIds())
				}
				for i, e := range n.GetEffects() {
					checkPassive(t, res, e, n.GetEffectIds()[i], rows[n.GetEffectIds()[i]])
					seen++
				}
			}
		}
	}
	if seen != 40 {
		t.Errorf("%d passive effects checked, want the 40 of the eight manuals", seen)
	}
	qing := bk.Manuals("qmj")[1].GetPassiveNodes()[3].GetEffects()[0]
	if qing.GetEffectId() != "qmj_qing_yuanying" || qing.GetStatusId() != "shield" || qing.GetMaxHpRatioBps() != 600 ||
		qing.GetDurationMs() != 3000 || qing.GetTriggerEvent() != "HIT" || qing.GetTriggerIcdMs() != 12000 ||
		qing.GetPvpSelfEffectScaleBps() != 5000 || qing.GetFlatValue() != 3 {
		t.Errorf("qmj_qing_yuanying %v", qing)
	}
}

func checkPassive(t *testing.T, res bind.Resolver, e *pb.PassiveEffectDisplay, id string, row map[string]any) {
	t.Helper()
	i := func(m map[string]any, k string) int64 { v, _ := m[k].(int64); return v }
	s := func(m map[string]any, k string) string { v, _ := m[k].(string); return v }
	tr, _ := row["trigger"].(map[string]any)
	var pvp int64
	if ref := s(row, "pvp_self_effect_scale_ref"); ref != "" {
		var err error
		if pvp, err = res.Int(ref); err != nil {
			t.Fatal(err)
		}
	}
	got := []any{e.GetEffectId(), e.GetNameKey(), e.GetFlatValue(), int64(e.GetCoefficientFp()), int64(e.GetDurationMs()),
		e.GetStatusId(), e.GetTriggerEvent(), e.GetTriggerCondition(), e.GetStatId(), int64(e.GetMaxHpRatioBps()),
		int64(e.GetTriggerIcdMs()), int64(e.GetTriggerChanceBps()), int64(e.GetTickIntervalMs()), int64(e.GetPvpSelfEffectScaleBps())}
	want := []any{id, s(row, "display_name_key"), i(row, "flat_value"), i(row, "coefficient_fp"), i(row, "duration_ms"),
		s(row, "status_id"), s(tr, "event"), s(tr, "condition"), s(row, "stat_id"), i(row, "max_hp_ratio_bps"),
		i(tr, "icd_ms"), i(tr, "chance_bps"), i(row, "tick_interval_ms"), pvp}
	if !slices.Equal(got, want) {
		t.Errorf("%s: got %v, want %v", id, got, want)
	}
}

// SkillDisplay 21–23: a class skill's unlock node, its manual (empty for
// core skills) and whether it is a finisher; the basic attack shows 0.
func TestDisplayManualFields(t *testing.T) {
	m := cast.New(book(t), debugOn)
	w, c, _ := rig(t, 5, "qmj_a1", "qmj_s1")
	ds := m.Displays(w, c)
	cases := []struct {
		id       string
		node     uint32
		manual   string
		finisher bool
	}{
		{"qmj_a0", 0, "", false},
		{"qmj_a1", 1, "", false},
		{"qmj_a2", 2, "", false},
		{"qmj_s1", 3, "qmj_sha", false},
		{"qmj_s2", 5, "qmj_sha", true},
		{"qmj_q2", 5, "qmj_qing", true},
	}
	for _, tc := range cases {
		d := displayOf(ds, tc.id)
		if d == nil || d.GetUnlockNode() != tc.node || d.GetManualId() != tc.manual || d.GetIsFinisher() != tc.finisher {
			t.Errorf("%s: %v", tc.id, d)
		}
	}
}
