package formal

import (
	"slices"
	"testing"
)

// ISS-118 / DEC-2026-089 data batch: node skills the A line asked for,
// area-skill target caps (DEC-2026-091 makes max_targets mandatory for area
// skills) and the skill displacement field.

// TestISS118NodeSkillIDs: 04 §5.3 (断岳被打断返还、剑气回环命中数护盾), §6.3
// (金身节点、震脉反击命中后减伤), §7.3 (封脉术对毒蚀目标禁疗提高)。
func TestISS118NodeSkillIDs(t *testing.T) {
	const set = "SKILL-MANUALS-V1"
	want := map[string][]string{
		"qmj_sha_yuanying":  {"qmj_s1"},
		"qmj_qing_yuanying": {"qmj_q1"},
		"zyw_jin_lianqi":    {"zyw_a2"},
		"zyw_jin_zhuji":     {"zyw_a2"},
		"zyw_xue_huashen":   {"zyw_x2"},
		"bcd_du_zhuji":      {"bcd_a3"},
	}
	skills := byKey(t, table(t, "skill/skills"), "id")
	for eff, ids := range want {
		key := "node." + eff + ".skill_ids"
		got := strs(valueOf(t, set, key))
		if !slices.Equal(got, ids) {
			t.Errorf("param:%s/%s = %v, want %v", set, key, got, ids)
		}
		for _, id := range got {
			if _, ok := skills[id]; !ok {
				t.Errorf("%s names unknown skill %s", key, id)
			}
		}
	}
}

// TestISS118AreaSkillsHaveMaxTargets: DEC-2026-091 area skills (shape other
// than NONE, SINGLE) give max_targets. 04 and 08 write no cap for the ten
// skills below, so the value 5 is provisional (ISS-119); every other area
// skill keeps its source value.
func TestISS118AreaSkillsHaveMaxTargets(t *testing.T) {
	provisional := []string{"qmj_a1", "qmj_q2", "zyw_j1", "zyw_x2", "bcd_a1", "bcd_d2", "wly_a2", "wly_f1",
		"soul_qiongqi", "soul_kuiniu"}
	for _, s := range table(t, "skill/skills") {
		id, shape := str(s["id"]), str(s["shape"])
		if shape == "NONE" || shape == "SINGLE" {
			continue
		}
		n, ok := s["max_targets"].(int64)
		if !ok || n < 1 {
			t.Errorf("area skill %s (shape %s) has no max_targets", id, shape)
			continue
		}
		if slices.Contains(provisional, id) && n != 5 {
			t.Errorf("%s max_targets = %d, want provisional 5 (ISS-119)", id, n)
		}
	}
}

// TestISS118SlowSign: 05 §2.1 gives MOVE_SPEED_BONUS no sign, 04 §8.2 writes
// "减速30%"; DEC-2026-092 stores the slow as a negative bonus (ISS-120), and
// bind treats a negative ratio source as a reduction with no slow special case.
func TestISS118SlowSign(t *testing.T) {
	e := byKey(t, table(t, "skill/effects"), "id")["wly_f1_slow"]
	if str(e["status_id"]) != "slow" || str(e["stat_id"]) != "MOVE_SPEED_BONUS" || ival(t, e["flat_value"]) != -3000 {
		t.Errorf("wly_f1_slow = %v, want slow status, MOVE_SPEED_BONUS -3000", e)
	}
}

// TestISS118SkillDisplacement: displacement_m is the displacement in metres
// of a skill whose source row states a fixed distance: 04 §5.2 御剑突进 6、
// §6.2 破阵冲 4、§8.2 御风步 4.5; 08 §7 裂魂突进 4、御风位移 5. 追魂剑（至多 8
// 米，随目标距离）与乘风返影（返回点至多 6 米）没有固定距离，留空。
// 黑水妖王第二阶段 P01 扑袭 6 米：设计原文未给，依据是总指挥裁决 ISS-299③（与 6m×1.5m 判定矩形等长，遇障碍停下）。
func TestISS118SkillDisplacement(t *testing.T) {
	skills := byKey(t, table(t, "skill/skills"), "id")
	want := map[string]int64{"qmj_a2": 6000, "zyw_a3": 4000, "wly_a3": 4500, "soul_qiongqi": 4000, "soul_yinglong": 5000,
		"w02_pounce_m208": 6000}
	for id, mm := range want {
		v, ok := skills[id]["displacement_m"]
		if !ok || v == nil {
			t.Errorf("%s has no displacement_m, want %d mm", id, mm)
			continue
		}
		if got := milli(t, v); got != mm {
			t.Errorf("%s displacement_m = %d mm, want %d", id, got, mm)
		}
	}
	for _, id := range []string{"qmj_s2", "wly_f2"} {
		if v := skills[id]["displacement_m"]; v != nil {
			t.Errorf("%s displacement_m = %v, source gives no fixed distance", id, v)
		}
	}
	for id, s := range skills {
		if _, has := want[id]; !has && s["displacement_m"] != nil {
			t.Errorf("%s has displacement_m without source", id)
		}
	}
}
