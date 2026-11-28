package bind

import (
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// manualSet holds the manual parameters without a field, including the node
// target skills (node.<effect>.skill_ids, ISS-101 ③, ISS-118).
const manualSet = "SKILL-MANUALS-V1"

// TimelineKit is the timeline kernel input bound from the configuration:
// kernel parameters and, per manual, the timeline contracts of its skills
// and its sect mechanics by realm (P0-D11; ISS-101).
type TimelineKit struct {
	Params   timeline.Params
	Realms   []build.RealmID // realm order; ManualKit.Mechanics is indexed by it
	Manuals  map[build.ManualID]ManualKit
	effects  map[string]effect
	statuses map[string]combat.StatusDef
}

// ManualKit is one manual's timeline input.
type ManualKit struct {
	Manual build.ManualID
	Class  build.ClassID
	Role   string // build_recommendation.role_id (23 §4.2)
	Basic  skill.Contract
	Bar    []skill.Contract // build_recommendation.skill_ids (23 §5)
	Skills map[build.SkillID]skill.Contract
	// Mechanics[i] holds the skill-level mechanics and the nodes of realms
	// 0..i (02_requirements/04 §5.3–§8.3).
	Mechanics []timeline.Mechanics
	// AssumeTarget lists the on-target statuses 04 §9.1 treats as always
	// present on the dummy (破绽, 兽印, 毒雾).
	AssumeTarget []string
	// Skipped lists the effects the kernel has no mechanism for.
	Skipped []string
}

// MechanicsAt returns the mechanics of a realm.
func (k TimelineKit) MechanicsAt(m build.ManualID, realm build.RealmID) (timeline.Mechanics, error) {
	mk, ok := k.Manuals[m]
	i := slices.Index(k.Realms, realm)
	if !ok || i < 0 {
		return timeline.Mechanics{}, fmt.Errorf("bind timeline: no mechanics for %s at %s", m, realm)
	}
	return mk.Mechanics[i], nil
}

// Contract turns a bound skill contract into its timeline contract (soul
// abilities go through here too): field damage ticks fold into the commit,
// repeated strikes multiply the coefficient, the first SHIELD effect is the
// self shield and only control statuses stay in ApplyEffectIDs, which the
// kernel reads as status IDs.
func (k TimelineKit) Contract(c skill.Contract) skill.Contract {
	out := c
	out.ApplyEffectIDs = nil
	var dmg int64
	var shieldDur, controlDur num.Millis
	for _, id := range c.ApplyEffectIDs {
		e, ok := k.effects[id]
		if !ok {
			continue
		}
		switch {
		case e.Handler == "" && e.Kind == "DAMAGE" && e.Status == "" && e.Tick > 0:
			dmg += e.Coef * ticks(e)
		case e.Handler == "repeat_strikes_on_status":
			out.Coefficient *= num.RatioFP(max(e.Flat, 1))
		case e.Kind == "SHIELD" && out.SelfShield == 0:
			out.SelfShield, shieldDur = num.BPS(e.MaxHP), e.Duration
		case isControl(k.statuses[e.Status]) && e.Duration > 0:
			out.ApplyEffectIDs = append(out.ApplyEffectIDs, e.Status)
			controlDur = max(controlDur, e.Duration)
		}
	}
	if out.Coefficient == 0 {
		out.Coefficient = num.RatioFP(dmg)
	}
	out.Duration = shieldDur
	if controlDur > 0 {
		out.Duration = controlDur
	}
	return out
}

// Timeline binds the kit; b must have bound attr, combat, skill and realm.
// The returned gaps list the effects the kernel cannot express.
func Timeline(src Source, b Bundle) (TimelineKit, []string, error) {
	for _, p := range []Package{Attr, Combat, Skill, Realm} {
		if err := b.Err(p); err != nil {
			return TimelineKit{}, nil, fmt.Errorf("bind timeline: %w", err)
		}
	}
	params, err := timelineParams(src, b)
	if err != nil {
		return TimelineKit{}, nil, err
	}
	k := TimelineKit{Params: params, Manuals: map[build.ManualID]ManualKit{}, effects: effectsByID(src), statuses: map[string]combat.StatusDef{}}
	for _, s := range b.Combat.Params.Control.Statuses {
		k.statuses[s.ID] = s
	}
	realms := slices.Clone(b.Realm.Params.Realms)
	sort.Slice(realms, func(i, j int) bool { return realms[i].Order < realms[j].Order })
	for _, r := range realms {
		k.Realms = append(k.Realms, r.Realm)
	}
	var gaps []string
	for _, m := range src.ActiveRows("skill/manuals") {
		mk, err := k.manual(src, b, m)
		if err != nil {
			return k, gaps, err
		}
		k.Manuals[mk.Manual] = mk
		for _, s := range mk.Skipped {
			gaps = append(gaps, string(mk.Manual)+" "+s)
		}
	}
	return k, gaps, nil
}

// timelineParams binds the kernel parameters: the step from
// COMBAT-MATRIX-V1 timeline.tick_hz (05_technology/01 §4.1) and the metric
// windows from power_formula_version (23 §4.1).
func timelineParams(src Source, b Bundle) (timeline.Params, error) {
	hz, err := Resolver{Src: src}.Int("param:" + matrixSet + "/timeline.tick_hz")
	if err != nil {
		return timeline.Params{}, fmt.Errorf("bind timeline: %w", err)
	}
	p := timeline.Params{FormulaVersion: "timeline/" + b.Combat.Params.FormulaVersion, Step: timeline.StepFromTickHz(int(hz)),
		Combat: b.Combat.Params, Skill: b.Skill.Params, Attr: b.Attr.Params}
	pf, err := oneRow(src, "combat/builds/power_formula_version")
	if err != nil {
		return p, fmt.Errorf("bind timeline: %w", err)
	}
	for _, e := range asList(pf["metrics"]) {
		m := asMap(e)
		w := num.Millis(intOf(m, "window_ms"))
		switch asString(m["metric_id"]) {
		case "DPS_60":
			p.Metrics.Window = w
		case "Burst_3":
			p.Metrics.BurstWindow = w
		case "Recovery_5":
			p.Metrics.RecoveryWindow = w
		}
	}
	return p, p.Validate()
}

// manual builds one manual's kit from skill/manuals, class/classes,
// build_recommendation, skill/skills and skill/effects.
func (k TimelineKit) manual(src Source, b Bundle, m map[string]any) (ManualKit, error) {
	mk := ManualKit{Manual: build.ManualID(asString(m["manual_id"])), Class: build.ClassID(asString(m["class_id"])), Skills: map[build.SkillID]skill.Contract{}}
	cls, err := classRow(src, string(mk.Class))
	if err != nil {
		return mk, err
	}
	basicID := build.SkillID(asString(cls["basic_attack_skill_id"]))
	for _, c := range b.Skill.Params.Skills {
		if c.Owner != string(mk.Class) || (c.Route != skill.RouteBasic && c.Route != skill.RouteCore && c.Route != string(mk.Manual)) {
			continue
		}
		tc := k.Contract(c)
		if c.SkillID == basicID && tc.Cooldown == 0 {
			tc.Cooldown = num.Millis(intOf(cls, "base_attack_interval_ms"))
		}
		mk.Skills[c.SkillID] = tc
	}
	basic, ok := mk.Skills[basicID]
	if !ok {
		return mk, fmt.Errorf("bind timeline: class %s basic attack %s not in skill/skills", mk.Class, basicID)
	}
	mk.Basic = basic
	if err := k.recommendation(src, &mk); err != nil {
		return mk, err
	}
	return mk, k.mechanics(src, b, m, &mk)
}

func classRow(src Source, id string) (map[string]any, error) {
	for _, r := range src.ActiveRows("class/classes") {
		if asString(r["class_id"]) == id {
			return r, nil
		}
	}
	return nil, fmt.Errorf("bind timeline: class/classes has no %s", id)
}

// recommendation reads the role and the standard bar (23 §4.2, §5).
func (k TimelineKit) recommendation(src Source, mk *ManualKit) error {
	for _, r := range src.ActiveRows("combat/builds/build_recommendation") {
		if asString(r["manual_id"]) != string(mk.Manual) {
			continue
		}
		mk.Role = asString(r["role_id"])
		for _, id := range stringsOf(r["skill_ids"]) {
			c, ok := mk.Skills[build.SkillID(id)]
			if !ok {
				return fmt.Errorf("bind timeline: %s bar skill %s is not a skill of the manual", mk.Manual, id)
			}
			mk.Bar = append(mk.Bar, c)
		}
		return nil
	}
	return fmt.Errorf("bind timeline: build_recommendation has no %s", mk.Manual)
}

// mechanics builds the per-realm mechanics: every skill-level effect of the
// manual's skills, then the nodes of each realm in order.
func (k TimelineKit) mechanics(src Source, b Bundle, m map[string]any, mk *ManualKit) error {
	res := Resolver{Src: src}
	x := mechCtx{basic: mk.Basic.SkillID}
	for id := range mk.Skills {
		x.skills = append(x.skills, id)
	}
	slices.Sort(x.skills)
	x.node = func(eff string) []build.SkillID {
		v, err := res.Value("param:" + manualSet + "/node." + eff + ".skill_ids")
		if err != nil {
			return nil
		}
		var out []build.SkillID
		for _, s := range stringsOf(v) {
			out = append(out, build.SkillID(s))
		}
		return out
	}
	x.metres = func(key string) (num.Millimetres, error) {
		mm, err := res.metres("param:" + manualSet + "/" + key)
		return num.Millimetres(mm), err
	}
	x.window = func(id build.SkillID) num.Millis {
		var w num.Millis
		for _, c := range b.Skill.Params.Skills {
			if c.SkillID == id {
				for _, e := range c.ApplyEffectIDs {
					w = max(w, k.effects[e].Duration)
				}
			}
		}
		return w
	}
	bld := &mechBuilder{statuses: k.statuses}
	for _, c := range b.Skill.Params.Skills {
		if _, ok := mk.Skills[c.SkillID]; !ok {
			continue
		}
		sx := x
		sx.owner, sx.ownerCoef = c.SkillID, c.Coefficient
		for _, id := range c.ApplyEffectIDs {
			if err := applySkillEffect(bld, sx, k.effects[id]); err != nil {
				return fmt.Errorf("bind timeline: %s effect %s: %w", mk.Manual, id, err)
			}
		}
	}
	nodes := map[string][]string{}
	for _, n := range asList(m["passive_nodes"]) {
		nm := asMap(n)
		nodes[asString(nm["realm_id"])] = stringsOf(nm["effect_ids"])
	}
	for _, realm := range k.Realms {
		for _, id := range nodes[string(realm)] {
			e, ok := k.effects[id]
			if !ok {
				return fmt.Errorf("bind timeline: %s node effect %s not in skill/effects", mk.Manual, id)
			}
			if err := applyNodeEffect(bld, x, e); err != nil {
				return fmt.Errorf("bind timeline: %s node %s: %w", mk.Manual, id, err)
			}
		}
		mk.Mechanics = append(mk.Mechanics, cloneMechanics(bld.m))
	}
	mk.Skipped = bld.skipped
	if len(mk.Mechanics) == 0 {
		return errors.New("bind timeline: no realms")
	}
	for _, r := range mk.Mechanics[len(mk.Mechanics)-1].Resources {
		if r.OnTarget && k.statuses[r.Status].Category != combat.CategoryDOT {
			mk.AssumeTarget = append(mk.AssumeTarget, r.Status)
		}
	}
	return nil
}

// cloneMechanics deep-copies the slices a later realm's nodes append to.
func cloneMechanics(m timeline.Mechanics) timeline.Mechanics {
	out := timeline.Mechanics{Cooldowns: slices.Clone(m.Cooldowns), Skills: slices.Clone(m.Skills), Distance: slices.Clone(m.Distance), Effects: slices.Clone(m.Effects),
		Buffs: slices.Clone(m.Buffs), ManaRefunds: slices.Clone(m.ManaRefunds), Shields: slices.Clone(m.Shields), Interrupts: slices.Clone(m.Interrupts)}
	for _, r := range m.Resources {
		r.Gains, r.Consumes = slices.Clone(r.Gains), slices.Clone(r.Consumes)
		out.Resources = append(out.Resources, r)
	}
	return out
}
