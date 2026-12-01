package qingming_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/content/skill/qingming"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// Register adds every behaviour and handler key the swordsman's rows name
// (skills.behavior_id, effects.handler_id of its skills and manual nodes)
// and refuses to register twice in one registry.
func TestRegisterKeys(t *testing.T) {
	reg := registry(t)
	for _, s := range allSkills {
		if b := configRow(t, string(s))["behavior_id"]; b != "" && b != "null" {
			if _, ok := reg.Skill(api.BehaviorID(b)); !ok {
				t.Errorf("%s: behavior_id %s not registered", s, b)
			}
		}
	}
	effects := []string{"qmj_a2_shield", "qmj_a2_super_armor", "qmj_a3_single_target", "qmj_s1_flaw_burst", "qmj_s2_flaw_required",
		"qmj_q1_sword_qi", "qmj_q1_single_target", "qmj_q2_field"}
	for _, realm := range []string{"lianqi", "zhuji", "jindan", "yuanying", "huashen"} {
		effects = append(effects, "qmj_sha_"+realm, "qmj_qing_"+realm)
	}
	for _, e := range effects {
		if h := configRow(t, e)["handler_id"]; h != "" {
			if _, ok := reg.Effect(api.HandlerID(h)); !ok {
				t.Errorf("%s: handler_id %s not registered", e, h)
			}
		}
	}
	if err := qingming.Register(reg); err == nil {
		t.Fatal("registering twice in one registry succeeded")
	}
}
