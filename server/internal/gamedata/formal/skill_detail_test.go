package formal

import (
	"strings"
	"testing"
)

// 技能详情（试玩反馈“技能提示太简单”）：剑修 8 个技能都带描述文案键（desc_key，
// SkillDisplay.description_key）与附加效果摘要文案键（effect_summary_key，
// SkillDisplay.effect_summary_key），键名按 loc.skill.<skill_id>.desc / .effect。
// Loader 按 Schema 校验（unevaluatedProperties: false），读得出即 Schema 接受了新列。
func TestSkillDetailKeysQMJ(t *testing.T) {
	rows := qmjRows(t)
	for _, w := range qmjSkills {
		r, ok := rows[w.id]
		if !ok {
			t.Fatalf("skill %s missing", w.id)
		}
		if got, want := str(r["desc_key"]), "loc.skill."+w.id+".desc"; got != want {
			t.Errorf("%s desc_key = %q, want %q", w.id, got, want)
		}
		if got, want := str(r["effect_summary_key"]), "loc.skill."+w.id+".effect"; got != want {
			t.Errorf("%s effect_summary_key = %q, want %q", w.id, got, want)
		}
	}
}

// 其余门派先不录 effect_summary_key（省略即无附加效果摘要）。
func TestSkillDetailKeysOtherSectsEmpty(t *testing.T) {
	for id, r := range qmjRows(t) {
		if strings.HasPrefix(id, "qmj_") {
			continue
		}
		if v, ok := r["effect_summary_key"]; ok && v != nil {
			t.Errorf("%s effect_summary_key = %v, want omitted until its sect is written", id, v)
		}
	}
}
