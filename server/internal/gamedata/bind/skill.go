package bind

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// skillSet is the parameter set of skill-table parameters without a field
// (budget ranges, function limits, exceptions; ISS-101, ISS-105).
const skillSet = "SKILL-SKILLS-V1"

// budgetTagPrefix marks the 02_requirements/04 §4.1 budget class in tags.
const budgetTagPrefix = "budget."

// Keys of SKILL-SKILLS-V1 the data line is asked to add (D.md 他方请求);
// read when present, reported as gaps while absent.
const (
	keyHPRatioWeight   = "mana.hp_ratio_weight"
	keyHardControl     = "mana.hard_control_per_second_fp"
	keyDisplacementPM  = "mana.displacement_per_metre_fp"
	keyLightFunction   = "mana.light_function_fp"
	keyHeavyFunction   = "mana.heavy_function_fp"
	keyPeakWindow      = "mana.peak_window_ms"
	keyMaxDisplacement = "displacement.max_single"
	keyFinisherDisp    = "displacement.max_finisher"
	keyCDRExempt       = "cooldown.cdr_exempt_groups"
	keySelfRadius      = "telegraph.self_radius_m"
)

// ErrMissingParam: a parameter the binding cannot do without is not in the
// configuration yet (requested from the data line).
var ErrMissingParam = errors.New("bind: required parameter not in the configuration yet")

func bindSkill(c *bctx) (skill.Params, error) {
	res := Resolver{Src: c.src}
	cr, err := oneRow(c.src, "combat/combat_rules")
	if err != nil {
		return skill.Params{}, err
	}
	r := rowReader{res: res, row: cr}
	floor := asMap(r.value(r.refStr("action_floor_ref")))
	p := skill.Params{
		FormulaVersion:       tableVersion(c.src, "skill/skills"),
		CooldownReductionCap: num.BPS(r.capOf("COOLDOWN_REDUCTION", "hard_cap_ref")),
		AttackSpeedCap:       num.BPS(r.capOf("ATTACK_SPEED", "hard_cap_ref")),
		MaxResource:          r.capOf("MP_MAX", "hard_cap_ref"),
	}
	p.MinCooldown, _ = mapMillis(floor, "min_cooldown")
	p.BasicIntervalFloor, _ = mapMillis(floor, "basic_interval")
	if r.err != nil {
		return p, r.err
	}
	opt := optParams{res: res, set: skillSet, c: c}
	p.MaxDisplacement = num.Millimetres(opt.metres(keyMaxDisplacement, "budget.displacement_max", "§10.3 单次位移上限（暂按 04§4.2 常规位移上限）"))
	p.FinisherDisplacement = num.Millimetres(opt.metres(keyFinisherDisp, "budget.displacement_max", "§10.3 终式长位移上限（暂与单次位移上限相同）"))
	p.TelegraphSelfRadius = num.Millimetres(opt.metresOrZero(keySelfRadius, "怪物无命中形状技能的自身预警圈半径；缺省不画圈"))
	p.CDRExemptGroups = opt.strings(keyCDRExempt, "§10.4 不吃冷却缩减的冷却组（技能表也没有冷却组字段）")
	if err := bindBar(c, &p); err != nil {
		return p, err
	}
	// A missing required parameter is returned last so the rest of the
	// binding can still be inspected.
	var missing error
	if p.Mana, err = bindMana(c, opt); err != nil {
		if !errors.Is(err, ErrMissingParam) {
			return p, err
		}
		missing = err
	}
	if p.Budget, err = bindBudget(res); err != nil {
		return p, err
	}
	if p.Skills, err = bindContracts(c); err != nil {
		return p, err
	}
	if opt.err != nil {
		return p, opt.err
	}
	return p, missing
}

func mapMillis(m map[string]any, k string) (num.Millis, bool) {
	v, ok := m[k].(int64)
	return num.Millis(v), ok
}

// bindBar reads the bar rules (02_requirements/04 §2.2): the class slots
// unlock at the distinct unlock nodes of the class's core skills; a manual
// carries its shallow skill and its finisher, the other manual only its
// shallow skill.
func bindBar(c *bctx, p *skill.Params) error {
	classes := c.src.ActiveRows("class/classes")
	if len(classes) == 0 {
		return fmt.Errorf("class/classes: no rows")
	}
	skills := map[string]map[string]any{}
	for _, s := range c.src.ActiveRows("skill/skills") {
		skills[asString(s["id"])] = s
	}
	var nodes []build.Node
	for _, id := range asList(classes[0]["active_skill_ids"]) {
		s := skills[asString(id)]
		if s == nil || s["route"] != nil {
			continue
		}
		if n := build.Node(intOf(s, "unlock_node")); !slices.Contains(nodes, n) {
			nodes = append(nodes, n)
		}
	}
	slices.Sort(nodes)
	p.SlotUnlockNodes = nodes
	manuals := c.src.ActiveRows("skill/manuals")
	if len(manuals) == 0 {
		return fmt.Errorf("skill/manuals: no rows")
	}
	m := manuals[0]
	for _, k := range []string{"shallow_skill_id", "finisher_skill_id"} {
		if asString(m[k]) != "" {
			p.CurrentManualMax++
		}
	}
	if asString(m["shallow_skill_id"]) != "" {
		p.OtherManualShallowMax = 1
	}
	return nil
}

func bindMana(c *bctx, opt optParams) (skill.ManaParams, error) {
	row, err := oneRow(c.src, "class/resource_rules")
	if err != nil {
		return skill.ManaParams{}, err
	}
	r := rowReader{res: Resolver{Src: c.src}, row: row}
	regenRef := r.refStr("base_regen_bps_ref")
	m := skill.ManaParams{
		Base:              num.RatioFP(r.intRef(r.sibling(regenRef, "cost_formula.base"))),
		PerBudget:         num.RatioFP(r.intRef(r.sibling(regenRef, "cost_formula.per_budget"))),
		PerCooldownSecond: num.RatioFP(r.intRef(r.sibling(regenRef, "cost_formula.per_cooldown_second"))),
		BaseRegen:         num.BPS(r.intRef(regenRef)),
	}
	if r.err != nil {
		return m, r.err
	}
	const why = "04§9.2 预算系数换算项"
	m.HPRatioWeight = opt.int(keyHPRatioWeight, why)
	m.HardControlPerSecond = num.RatioFP(opt.int(keyHardControl, why))
	m.DisplacementPerMetre = num.RatioFP(opt.int(keyDisplacementPM, why))
	m.LightFunction = num.RatioFP(opt.int(keyLightFunction, why))
	m.HeavyFunction = num.RatioFP(opt.int(keyHeavyFunction, why))
	m.PeakWindow = num.Millis(opt.int(keyPeakWindow, "04§4.1 三秒峰值窗口"))
	if m.PeakWindow <= 0 {
		return m, fmt.Errorf("%w: param:%s/%s (04§4.1 峰值窗口；skill.ManaParams 校验要求为正)", ErrMissingParam, skillSet, keyPeakWindow)
	}
	return m, nil
}

// budget range columns in SKILL-SKILLS-V1 (budget.range.<class>.<column>).
var rangeColumns = []string{"coef_min", "coef_max", "cd_min", "cd_max", "hp_min", "hp_max", "control_min", "control_max"}

func bindBudget(res Resolver) (skill.BudgetParams, error) {
	ps, ok := res.Src.ParamSet(skillSet)
	if !ok {
		return skill.BudgetParams{}, fmt.Errorf("parameter set %s not loaded", skillSet)
	}
	var classes []string
	for k := range ps.Params {
		if rest, ok := strings.CutPrefix(k, "budget.range."); ok {
			cls, _, _ := strings.Cut(rest, ".")
			if !slices.Contains(classes, cls) {
				classes = append(classes, cls)
			}
		}
	}
	slices.Sort(classes)
	var b skill.BudgetParams
	for _, cls := range classes {
		v := map[string]int64{}
		for _, col := range rangeColumns {
			if p, ok := ps.Params["budget.range."+cls+"."+col]; ok {
				v[col], _ = p.Value.(int64)
			}
		}
		b.Ranges = append(b.Ranges, skill.BudgetRange{
			Class:   strings.ToUpper(cls),
			CoefMin: num.RatioFP(v["coef_min"]), CoefMax: num.RatioFP(v["coef_max"]),
			CooldownMin: num.Millis(v["cd_min"]), CooldownMax: num.Millis(v["cd_max"]),
			HPRatioMin: num.BPS(v["hp_min"]), HPRatioMax: num.BPS(v["hp_max"]),
			ControlMin: num.Millis(v["control_min"]), ControlMax: num.Millis(v["control_max"]),
		})
	}
	var err error
	ref := "param:" + skillSet + "/"
	var dmin, dmax int64
	if dmin, err = res.metres(ref + "budget.displacement_min"); err != nil {
		return b, err
	}
	if dmax, err = res.metres(ref + "budget.displacement_max"); err != nil {
		return b, err
	}
	b.DisplacementMin, b.DisplacementMax = num.Millimetres(dmin), num.Millimetres(dmax)
	shield, err := res.Int(ref + "budget.self_shield_max")
	b.SelfShieldMax = num.BPS(shield)
	return b, err
}

// skillExceptions reads the §4.3 exception register (budget.exceptions).
func skillExceptions(src Source) []skill.BudgetException {
	v, err := Resolver{Src: src}.Value("param:" + skillSet + "/budget.exceptions")
	if err != nil {
		return nil
	}
	var out []skill.BudgetException
	for _, id := range asList(v) {
		out = append(out, skill.BudgetException{SkillID: build.SkillID(asString(id)), Reason: "02_requirements/04§4.3"})
	}
	return out
}

// metres resolves a _m parameter to millimetres.
func (r Resolver) metres(ref string) (int64, error) {
	v, err := r.Value(ref)
	if err != nil {
		return 0, err
	}
	return metresToMillimetres(v)
}

// metresField reads an optional metre field of a row (null reads as 0).
func metresField(row map[string]any, key string) (num.Millimetres, error) {
	v := row[key]
	if v == nil {
		return 0, nil
	}
	mm, err := metresToMillimetres(v)
	return num.Millimetres(mm), err
}
