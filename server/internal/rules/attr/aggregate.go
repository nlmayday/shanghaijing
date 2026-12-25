package attr

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// aggState is what ApplyConditions needs to re-aggregate a snapshot: the
// unconditional sources and the context of the original aggregation. It is
// never modified after Aggregate returns.
type aggState struct {
	layer   Layer
	anchors NodeAnchors
	sources []Source // all sources, sorted; conditional ones are re-checked
}

// statAcc is one stat's accumulation: permanent sources and combat sources.
type statAcc struct {
	perm, comb acc
}

// result is one stat's outcome in the requested layer.
type result struct {
	permU, permC int64 // permanent layer uncapped and capped
	combU, combC int64 // combined layer uncapped and capped (= perm for permanent)
	value        int64 // effective value after floors and attack shaping
	cap          int64
	hasCap       bool
	permCap      int64 // resolved permanent cap; meaningful when hasCap
	combCap      int64 // resolved combat cap; meaningful when hasCap
	noPerm       bool  // the cap row forbids permanent sources
}

// Validate checks the parameters.
func (p Params) Validate() error {
	if p.FormulaVersion == "" || p.CapVersion == "" {
		return fmt.Errorf("%w: formula and cap versions are required", ErrInvalidParams)
	}
	if p.AttackSpread < 0 || p.AttackSpread >= num.BPSScale {
		return fmt.Errorf("%w: attack spread %d outside [0, 10000)", ErrInvalidParams, p.AttackSpread)
	}
	return p.validateCaps()
}

func (p Params) authorised(g Group) bool { return slices.Contains(p.AuthorisedMultipliers, g) }

func validStat(s StatID) bool {
	if s == StatAtkAverage {
		return true
	}
	_, ok := s.Index()
	return ok
}

func (p Params) checkSource(s Source) error {
	switch {
	case s.ID == "":
		return fmt.Errorf("%w: empty source ID", ErrInvalidSource)
	case !validStat(s.Stat):
		return fmt.Errorf("%w: source %s: unknown stat %q", ErrInvalidSource, s.ID, s.Stat)
	case s.Kind < KindFixed || s.Kind > KindIndependentMultiplier:
		return fmt.Errorf("%w: source %s: invalid kind %d", ErrInvalidSource, s.ID, s.Kind)
	case s.Layer != LayerPermanent && s.Layer != LayerCombat:
		return fmt.Errorf("%w: source %s: invalid layer %d", ErrInvalidSource, s.ID, s.Layer)
	case s.Kind == KindIndependentMultiplier && !p.authorised(s.Group):
		return fmt.Errorf("%w: source %s group %q", ErrUnauthorisedMultiplier, s.ID, s.Group)
	case s.Layer == LayerPermanent && p.noPermanentSource(s.Stat):
		return fmt.Errorf("%w: source %s on %s", ErrNoPermanentSource, s.ID, s.Stat)
	}
	return nil
}

func holds(conds []ConditionTag, ctx []ConditionTag) bool {
	for _, c := range conds {
		if !slices.Contains(ctx, c) {
			return false
		}
	}
	return true
}

func compareSources(a, b Source) int {
	if c := strings.Compare(string(a.ID), string(b.ID)); c != 0 {
		return c
	}
	if c := strings.Compare(string(a.Stat), string(b.Stat)); c != 0 {
		return c
	}
	if c := strings.Compare(string(a.Group), string(b.Group)); c != 0 {
		return c
	}
	if a.Raw != b.Raw {
		if a.Raw < b.Raw {
			return -1
		}
		return 1
	}
	return int(a.Kind)*4 + int(a.Layer) - int(b.Kind)*4 - int(b.Layer)
}

// fanOut returns the panel stats a source writes to.
func fanOut(s StatID) (StatIndex, StatIndex, bool) {
	if s == StatAtkAverage {
		lo, _ := StatAtkMin.Index()
		hi, _ := StatAtkMax.Index()
		return lo, hi, true
	}
	i, _ := s.Index()
	return i, i, false
}

// Aggregate builds the panel of one layer from sources. For LayerCombat it
// caps permanent sources first, then adds combat sources (§10).
func Aggregate(p Params, layer Layer, sources []Source, ctx Context) (Aggregated, error) {
	if err := p.Validate(); err != nil {
		return Aggregated{}, err
	}
	if layer != LayerPermanent && layer != LayerCombat {
		return Aggregated{}, fmt.Errorf("%w: layer %d", ErrInvalidParams, layer)
	}
	sorted := slices.Clone(sources)
	slices.SortFunc(sorted, compareSources)
	var cond []Source
	for _, s := range sorted {
		if err := p.checkSource(s); err != nil {
			return Aggregated{}, err
		}
		if len(s.Conditions) > 0 {
			cond = append(cond, s)
		}
	}
	res, err := p.compute(layer, sorted, ctx.Conditions, ctx.Anchors)
	if err != nil {
		return Aggregated{}, err
	}
	snap := Snapshot{
		PanelVersion: ctx.PanelVersion,
		Layer:        layer,
		Conditional:  cond,
		state:        &aggState{layer: layer, anchors: ctx.Anchors, sources: sorted},
	}
	for i := range res {
		snap.Values[i] = res[i].value
	}
	if r := res[moveSpeedIndex]; r.hasCap {
		snap.MoveSpeedCap = r.cap
	}
	panel := p.panel(layer, sorted, ctx, &res)
	return Aggregated{Panel: panel, Snapshot: snap}, nil
}

// ApplyConditions folds the snapshot's conditional sources whose tags hold in
// ctx and re-applies caps, returning the snapshot used for one settlement.
// Caps use the anchors of the original aggregation; ctx supplies only the
// conditions that hold now.
func ApplyConditions(p Params, s Snapshot, ctx Context) (Snapshot, error) {
	if len(s.Conditional) == 0 {
		return s, nil
	}
	if s.state == nil {
		return Snapshot{}, fmt.Errorf("%w: snapshot carries conditional sources but no aggregation state", ErrInvalidSource)
	}
	if err := p.Validate(); err != nil {
		return Snapshot{}, err
	}
	res, err := p.compute(s.state.layer, s.state.sources, ctx.Conditions, s.state.anchors)
	if err != nil {
		return Snapshot{}, err
	}
	out := s
	for i := range res {
		out.Values[i] = res[i].value
	}
	return out, nil
}

// WithCombatSources re-aggregates a snapshot with extra combat-layer sources
// (the effects on an entity: buffs and debuffs, architecture §3 provider
// "effect", rule D3 way 1). A snapshot from Aggregate is recomputed from its
// own sources plus extra, with ctx's conditions and the original anchors, so
// permanent caps come first and the combat cap bounds the sum (§10). A
// snapshot without aggregation state (a bare panel) takes its values as the
// permanent layer and adds extra through the same formula without caps: a
// bare panel carries no cap table. Every extra source must be a combat
// source. The input snapshot is not modified.
func WithCombatSources(p Params, s Snapshot, extra []Source, ctx Context) (Snapshot, error) {
	for _, e := range extra {
		if err := p.checkSource(e); err != nil {
			return Snapshot{}, err
		}
		if e.Layer != LayerCombat {
			return Snapshot{}, fmt.Errorf("%w: effect source %s is not a combat source", ErrInvalidSource, e.ID)
		}
	}
	if s.state == nil {
		return bareWith(s, extra)
	}
	if err := p.Validate(); err != nil {
		return Snapshot{}, err
	}
	src := append(slices.Clone(s.state.sources), extra...)
	slices.SortFunc(src, compareSources)
	res, err := p.compute(s.state.layer, src, ctx.Conditions, s.state.anchors)
	if err != nil {
		return Snapshot{}, err
	}
	out := s
	for i := range res {
		out.Values[i] = res[i].value
	}
	return out, nil
}

// bareWith adds combat sources to a snapshot without aggregation state.
func bareWith(s Snapshot, extra []Source) (Snapshot, error) {
	if len(extra) == 0 {
		return s, nil
	}
	src := make([]Source, 0, NumStats+len(extra))
	for i, v := range s.Values {
		if v != 0 {
			src = append(src, Source{ID: "panel", Stat: StatIndex(i).ID(), Kind: KindFixed, Layer: LayerPermanent, Raw: v})
		}
	}
	src = append(src, extra...)
	res, err := Params{}.compute(LayerCombat, src, nil, NodeAnchors{})
	if err != nil {
		return Snapshot{}, err
	}
	out := s
	for i := range res {
		out.Values[i] = res[i].value
	}
	return out, nil
}

// compute accumulates the active sources and evaluates every stat.
func (p Params) compute(layer Layer, src []Source, conds []ConditionTag, anchors NodeAnchors) ([NumStats]result, error) {
	var res [NumStats]result
	if err := p.checkAnchors(anchors); err != nil {
		return res, err
	}
	accs, err := accumulate(layer, src, conds)
	if err != nil {
		return res, err
	}
	for i := range accs {
		r, err := p.evalStat(StatIndex(i), layer, accs[i], conds, anchors)
		if err != nil {
			return res, fmt.Errorf("attr: %s: %w", StatIndex(i).ID(), err)
		}
		res[i] = r
	}
	if err := p.shapeAttack(&res, layer, conds, anchors); err != nil {
		return res, fmt.Errorf("attr: attack: %w", err)
	}
	return res, nil
}

// accumulate sums the active sources of every stat by layer: the one
// accumulation behind both the values and their attribution.
func accumulate(layer Layer, src []Source, conds []ConditionTag) ([NumStats]statAcc, error) {
	var accs [NumStats]statAcc
	for _, s := range src {
		if s.Layer == LayerCombat && layer == LayerPermanent {
			continue
		}
		if !holds(s.Conditions, conds) {
			continue
		}
		lo, hi, two := fanOut(s.Stat)
		for _, i := range []StatIndex{lo, hi}[:1+boolInt(two)] {
			a := &accs[i].perm
			if s.Layer == LayerCombat {
				a = &accs[i].comb
			}
			if err := a.add(s); err != nil {
				return accs, err
			}
		}
	}
	return accs, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// evalStat evaluates one stat: permanent value capped by the permanent cap,
// then the combat increment added on top and capped by the combat cap (§10).
// ATK_MIN and ATK_MAX are capped together in shapeAttack.
func (p Params) evalStat(i StatIndex, layer Layer, a statAcc, conds []ConditionTag, anchors NodeAnchors) (result, error) {
	var r result
	var err error
	if r.permU, err = a.perm.eval(); err != nil {
		return r, err
	}
	r.combU = r.permU
	if layer == LayerCombat {
		all, err := a.perm.merged(a.comb)
		if err != nil {
			return r, err
		}
		if r.combU, err = all.eval(); err != nil {
			return r, err
		}
	}
	rule, capped := p.capRule(i.ID(), conds)
	if i.ID() == StatAtkMin || i.ID() == StatAtkMax {
		capped = false
	}
	pc, cc := r.permU, r.combU
	if capped {
		if pc, cc, err = layerCaps(rule, anchors); err != nil {
			return r, err
		}
	}
	r.permC = min(r.permU, pc)
	r.combC = r.permC
	if layer == LayerCombat {
		if r.combC, err = num.SafeAdd(r.permC, r.combU-r.permU); err != nil {
			return r, err
		}
		r.combC = min(r.combC, cc)
	}
	r.value = max(r.combC, statFloor(i, rule.Min))
	if capped {
		r.hasCap, r.permCap, r.combCap, r.noPerm = true, pc, cc, rule.NoPermanentSource
		r.cap = pc
		if layer == LayerCombat {
			r.cap = cc
		}
	}
	return r, nil
}

// capInterval scales lo and hi by the same ratio so that their average does
// not exceed cap; the interval radius scales with it (§10.1).
func capInterval(lo, hi, cp int64) (int64, int64, error) {
	sum, err := num.SafeAdd(lo, hi)
	if err != nil || sum <= 2*cp || sum <= 0 {
		return lo, hi, err
	}
	nlo, err := num.MulDiv(lo, 2*cp, sum, num.Floor)
	if err != nil {
		return 0, 0, err
	}
	nhi, err := num.MulDiv(hi, 2*cp, sum, num.Floor)
	return nlo, nhi, err
}

// shapeAttack caps the attack interval by its average (permanent first, then
// the combat increment), keeps ATK_MAX ≥ ATK_MIN ≥ 0 and, when AttackSpread
// is set, derives the interval from the average (§3.2):
// ATK_MIN = floor(avg × (1 − spread)), ATK_MAX = 2 × avg − ATK_MIN.
func (p Params) shapeAttack(res *[NumStats]result, layer Layer, conds []ConditionTag, anchors NodeAnchors) error {
	li, _ := StatAtkMin.Index()
	hi, _ := StatAtkMax.Index()
	lo, up := &res[li], &res[hi]
	lo.permC, lo.combC, up.permC, up.combC = lo.permU, lo.combU, up.permU, up.combU
	if rule, ok := p.capRule(StatAtkAverage, conds); ok {
		pc, cc, err := layerCaps(rule, anchors)
		if err != nil {
			return err
		}
		if lo.permC, up.permC, err = capInterval(lo.permU, up.permU, pc); err != nil {
			return err
		}
		lo.combC = lo.permC + (lo.combU - lo.permU)
		up.combC = up.permC + (up.combU - up.permU)
		if lo.combC, up.combC, err = capInterval(lo.combC, up.combC, cc); err != nil {
			return err
		}
		lo.hasCap, up.hasCap = true, true
		lo.permCap, lo.combCap, up.permCap, up.combCap = pc, cc, pc, cc
		lo.noPerm, up.noPerm = rule.NoPermanentSource, rule.NoPermanentSource
		lo.cap, up.cap = pc, pc
		if layer == LayerCombat {
			lo.cap, up.cap = cc, cc
		}
	}
	mn, mx := lo.combC, up.combC
	if p.AttackSpread > 0 {
		avg, err := num.DivFloor(max(mn, 0)+max(mx, 0), 2)
		if err != nil {
			return err
		}
		if mn, err = num.MulDiv(avg, num.BPSScale-int64(p.AttackSpread), num.BPSScale, num.Floor); err != nil {
			return err
		}
		mx = 2*avg - mn
	}
	mn = max(mn, 0)
	lo.value, up.value = mn, max(mx, mn)
	return nil
}

// panel builds the detailed view with one audit row per source (§10.5).
// All detail rows share one backing array sized up front.
func (p Params) panel(layer Layer, src []Source, ctx Context, res *[NumStats]result) Panel {
	var counts [NumStats]int
	total := 0
	for _, s := range src {
		if s.Layer == LayerCombat && layer == LayerPermanent {
			continue
		}
		lo, hi, two := fanOut(s.Stat)
		counts[lo]++
		total++
		if two {
			counts[hi]++
			total++
		}
	}
	backing := make([]SourceDetail, 0, total)
	var rows [NumStats][]SourceDetail
	for i := range rows {
		rows[i] = backing[len(backing) : len(backing) : len(backing)+counts[i]]
		backing = backing[:len(backing)+counts[i]]
	}
	for _, s := range src {
		if s.Layer == LayerCombat && layer == LayerPermanent {
			continue
		}
		lo, hi, two := fanOut(s.Stat)
		rows[lo] = append(rows[lo], p.detail(s, ctx, &res[lo]))
		if two {
			rows[hi] = append(rows[hi], p.detail(s, ctx, &res[hi]))
		}
	}
	if ctx.Attribute {
		p.attribute(layer, src, ctx.Conditions, res, &rows)
	}
	stats := make(map[StatID]StatValue, NumStats)
	for i := range res {
		id := StatIndex(i).ID()
		r := &res[i]
		stats[id] = StatValue{Stat: id, Effective: r.value, Cap: r.cap, HasCap: r.hasCap, Overflow: r.combU - r.combC, Sources: rows[i],
			PermanentCap: r.permCap, CombatCap: r.combCap, HasPermanentCap: r.hasCap && !r.noPerm, HasCombatCap: r.hasCap,
			Adjustment: r.value - r.combC}
		if ctx.Attribute {
			stats[id] = withAdjustment(stats[id])
		}
	}
	return Panel{
		Version:        ctx.PanelVersion,
		Layer:          layer,
		FormulaVersion: p.FormulaVersion,
		CapVersion:     p.CapVersion,
		Stats:          stats,
	}
}

func (p Params) detail(s Source, ctx Context, r *result) SourceDetail {
	d := SourceDetail{
		SourceID: s.ID, Group: s.Group, Raw: s.Raw, CapVersion: p.CapVersion,
		Conditions: s.Conditions, Active: holds(s.Conditions, ctx.Conditions),
	}
	if !d.Active {
		return d
	}
	// Overflow is attributed in proportion: permanent sources share the
	// permanent cut, combat sources share the cut of the combat increment.
	if s.Layer == LayerPermanent {
		d.Effective = scaleBy(s.Raw, r.permC, r.permU)
	} else {
		d.Effective = scaleBy(s.Raw, r.combC-r.permC, r.combU-r.permU)
	}
	d.Overflow = s.Raw - d.Effective
	return d
}

// SampleAttack draws attack A in [ATK_MIN, ATK_MAX] from an RNG_COMBAT stream
// (02_requirements/05 §3.2): A = ATK_MIN + (ATK_MAX − ATK_MIN) × U, U ∈ [0,1).
// It always consumes exactly one draw. The float is kept until the formula's
// floor step.
func SampleAttack(p Params, snap Snapshot, s rng.Stream) (float64, error) {
	lo, _ := snap.Get(StatAtkMin)
	hi, _ := snap.Get(StatAtkMax)
	if lo < 0 || hi < lo {
		return 0, fmt.Errorf("%w: attack range [%d, %d]", ErrInvalidSource, lo, hi)
	}
	return num.LerpF(float64(lo), float64(hi), s.Float64()), nil
}

// Collect gathers the sources of all providers in a stable order (by key),
// so that aggregation is independent of provider registration order.
func Collect(providers []SourceProvider) ([]Source, error) {
	out, _, err := collect(providers, false)
	return out, err
}

// CollectOwned is Collect that also returns, per source, the provider it
// came from (the character window groups sources by provider, UI-CHAR-002).
func CollectOwned(providers []SourceProvider) ([]Source, []SourceProvider, error) {
	return collect(providers, true)
}

func collect(providers []SourceProvider, owned bool) ([]Source, []SourceProvider, error) {
	ps := slices.Clone(providers)
	slices.SortStableFunc(ps, func(a, b SourceProvider) int {
		ka, kb := a.ProviderKey(), b.ProviderKey()
		if c := strings.Compare(string(ka.Kind), string(kb.Kind)); c != 0 {
			return c
		}
		return strings.Compare(ka.ID, kb.ID)
	})
	var out []Source
	var owners []SourceProvider
	for _, pr := range ps {
		var err error
		if out, err = pr.AppendSources(out); err != nil {
			return nil, nil, fmt.Errorf("attr: provider %s/%s: %w", pr.ProviderKey().Kind, pr.ProviderKey().ID, err)
		}
		for owned && len(owners) < len(out) {
			owners = append(owners, pr)
		}
	}
	return out, owners, nil
}
