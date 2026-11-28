package bind

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// configID converts a design object code (QMJ-A0) to the configuration row
// ID spelling of DEC-2026-081 (qmj_a0). Row IDs read from the configuration
// go through the same function so the comparison holds before and after the
// data line renames hyphens to underscores.
func configID(code string) string {
	return strings.ReplaceAll(strings.ToLower(code), "-", "_")
}

// The skill package binds from the formal configuration and agrees with the
// A line's catalog (P0-D11 测试先行第 1、2 条, skill).
func TestSkillBindsFromFormalConfig(t *testing.T) {
	snap := formalSnapshot(t)
	b := Bind(snap)
	p := b.Skill.Params
	if err := b.Err(Skill); err != nil {
		if !errors.Is(err, ErrMissingParam) {
			t.Fatalf("skill: %v", err)
		}
		// 标注：mana.peak_window_ms 等参数等数据线录入（D.md 他方请求）；
		// 在那之前 Validate 不过，其余字段照样核对。
		t.Logf("skill binding waits for data: %v", err)
		p, err = bindSkill(&bctx{src: snap})
		if !errors.Is(err, ErrMissingParam) {
			t.Fatalf("direct binding: %v", err)
		}
		b.SkillExceptions = skillExceptions(snap)
		probe := p
		probe.Mana.PeakWindow = 1
		if err := probe.Validate(); err != nil {
			t.Errorf("everything but the missing parameter must validate: %v", err)
		}
	}
	var head struct {
		Params struct {
			CDRCap         int64 `json:"cooldown_reduction_cap_bps"`
			MinCooldown    int64 `json:"min_cooldown_ms"`
			AttackSpeedCap int64 `json:"attack_speed_cap_bps"`
			BasicFloor     int64 `json:"basic_interval_floor_ms"`
			MaxDisp        int64 `json:"max_displacement_mm"`
			MaxResource    int64 `json:"max_resource"`
			SlotUnlock     []int `json:"slot_unlock_nodes"`
			CurrentMax     int   `json:"current_manual_max"`
			OtherShallow   int   `json:"other_manual_shallow_max"`
		} `json:"params"`
	}
	readJSON(t, filepath.Join("..", "..", "rules", "skill", "testdata", "skills.json"), &head)
	w := head.Params
	if int64(p.CooldownReductionCap) != w.CDRCap || int64(p.MinCooldown) != w.MinCooldown || int64(p.AttackSpeedCap) != w.AttackSpeedCap ||
		int64(p.BasicIntervalFloor) != w.BasicFloor || int64(p.MaxDisplacement) != w.MaxDisp || p.MaxResource != w.MaxResource ||
		p.CurrentManualMax != w.CurrentMax || p.OtherManualShallowMax != w.OtherShallow || len(p.SlotUnlockNodes) != len(w.SlotUnlock) {
		t.Errorf("skill params %+v, want %+v", p, w)
	}
	for i, n := range w.SlotUnlock {
		if i < len(p.SlotUnlockNodes) && int(p.SlotUnlockNodes[i]) != n {
			t.Errorf("slot %d unlocks at %d, want %d", i, p.SlotUnlockNodes[i], n)
		}
	}
	var cat struct {
		Mana struct {
			Base        int64 `json:"base_fp"`
			PerBudget   int64 `json:"per_budget_fp"`
			PerCooldown int64 `json:"per_cooldown_second_fp"`
			BaseRegen   int64 `json:"base_regen_bps"`
		} `json:"mana_params"`
		Ranges []struct {
			Class   string `json:"class"`
			CoefMin int64  `json:"coef_min_fp"`
			CoefMax int64  `json:"coef_max_fp"`
			CDMin   int64  `json:"cd_min_ms"`
			CDMax   int64  `json:"cd_max_ms"`
			HPMin   int64  `json:"hp_min_bps"`
			HPMax   int64  `json:"hp_max_bps"`
			CtlMin  int64  `json:"control_min_ms"`
			CtlMax  int64  `json:"control_max_ms"`
		} `json:"budget_ranges"`
		Limits struct {
			DispMin    int64 `json:"displacement_min_mm"`
			DispMax    int64 `json:"displacement_max_mm"`
			SelfShield int64 `json:"self_shield_max_bps"`
		} `json:"function_limits"`
		Skills []struct {
			ID     string `json:"id"`
			CD     int64  `json:"cd_ms"`
			Budget int64  `json:"budget_fp"`
			Mana   int64  `json:"mana"`
		} `json:"skills"`
	}
	readJSON(t, filepath.Join("..", "..", "rules", "skill", "testdata", "catalog.json"), &cat)
	m := p.Mana
	if int64(m.Base) != cat.Mana.Base || int64(m.PerBudget) != cat.Mana.PerBudget || int64(m.PerCooldownSecond) != cat.Mana.PerCooldown || int64(m.BaseRegen) != cat.Mana.BaseRegen {
		t.Errorf("mana %+v, want %+v", m, cat.Mana)
	}
	bl := p.Budget
	if int64(bl.DisplacementMin) != cat.Limits.DispMin || int64(bl.DisplacementMax) != cat.Limits.DispMax || int64(bl.SelfShieldMax) != cat.Limits.SelfShield {
		t.Errorf("function limits %+v, want %+v", bl, cat.Limits)
	}
	for _, wr := range cat.Ranges {
		var got *skill.BudgetRange
		for i := range bl.Ranges {
			if bl.Ranges[i].Class == wr.Class {
				got = &bl.Ranges[i]
			}
		}
		if got == nil {
			t.Errorf("budget range %s missing", wr.Class)
			continue
		}
		g := []int64{int64(got.CoefMin), int64(got.CoefMax), int64(got.CooldownMin), int64(got.CooldownMax), int64(got.HPRatioMin), int64(got.HPRatioMax), int64(got.ControlMin), int64(got.ControlMax)}
		if !equalInts(g, []int64{wr.CoefMin, wr.CoefMax, wr.CDMin, wr.CDMax, wr.HPMin, wr.HPMax, wr.CtlMin, wr.CtlMax}) {
			t.Errorf("budget range %s = %v, want %+v", wr.Class, g, wr)
		}
	}
	byID := map[string]skill.Contract{}
	for _, c := range p.Skills {
		byID[configID(string(c.SkillID))] = c
	}
	for _, ws := range cat.Skills {
		c, ok := byID[configID(ws.ID)]
		if !ok {
			t.Errorf("skill %s missing", ws.ID)
			continue
		}
		mana, err := skill.ManaCost(p, c)
		if err != nil || mana != ws.Mana || c.Cost != ws.Mana || int64(c.Cooldown) != ws.CD || int64(c.BudgetCoefficient) != ws.Budget {
			t.Errorf("skill %s: mana %d (%v), cost %d, cd %d, budget %d; want %+v", ws.ID, mana, err, c.Cost, c.Cooldown, c.BudgetCoefficient, ws)
		}
	}
	if len(BudgetExceptions(b)) == 0 {
		t.Error("budget exception register not bound")
	}
}
