package check

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

const (
	chk006 = "CFG-CHK-006"
	chk013 = "CFG-CHK-013"
	chk016 = "CFG-CHK-016"
	chk020 = "CFG-CHK-020"
	chk021 = "CFG-CHK-021"
	chk023 = "CFG-CHK-023"
	chk024 = "CFG-CHK-024"
)

// qualityOrder is item/qualities by order when loaded, else the targets.
func (c *Context) qualityOrder() []string {
	rows := c.rows("item/qualities")
	if len(rows) == 0 {
		return c.Targets.Qualities
	}
	slices.SortFunc(rows, func(a, b gamedata.Row) int {
		x, _ := intv(a.Data, "order")
		y, _ := intv(b.Data, "order")
		return int(x - y)
	})
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, str(r.Data, "quality_id"))
	}
	return out
}

// weights checks a quality-weight map: integer, non-negative, positive sum.
func weights(id string, r gamedata.Row, path string, m map[string]any) []Finding {
	var out []Finding
	var sum int64
	for _, q := range sortedKeys(m) {
		switch v := m[q].(type) {
		case int64:
			if v < 0 {
				out = append(out, fail(id, r, path+"/"+q, "weight %d is negative", v))
			}
			sum += v
		default:
			out = append(out, fail(id, r, path+"/"+q, "weight of %s must be an integer, got %v", q, v))
		}
	}
	if sum == 0 && len(out) == 0 {
		out = append(out, fail(id, r, path, "weights sum to 0"))
	}
	return out
}

// checkLootPools is CFG-CHK-006: every quality pool has integer weights with
// a positive sum, and keeps a positive sum after each quality cap of the
// filter its loot profiles use (for the ranks of the monsters using them);
// death roll counts are non-negative integers.
func checkLootPools(c *Context) []Finding {
	var out []Finding
	pools := map[string]map[string]any{}
	for _, t := range []string{"loot/quality_pools", "soul/soul_quality_pools"} {
		for _, r := range c.rows(t) {
			w := obj(r.Data, "quality_weights")
			out = append(out, weights(chk006, r, "/quality_weights", w)...)
			if t == "loot/quality_pools" {
				pools[rowID(r)] = w
			}
		}
	}
	filters := map[string][]any{}
	for _, r := range c.rows("loot/source_filters") {
		filters[rowID(r)] = list(r.Data, "quality_caps")
	}
	ranks := map[string][]string{} // loot profile -> monster ranks
	for _, m := range c.rows("monster/monster_templates") {
		p := str(m.Data, "loot_profile_id")
		ranks[p] = append(ranks[p], str(m.Data, "rank"))
	}
	order := c.qualityOrder()
	for _, p := range c.rows("loot/loot_profiles") {
		switch v := p.Data["death_roll_count"].(type) {
		case int64:
			if v < 0 {
				out = append(out, fail(chk006, p, "/death_roll_count", "death_roll_count %d is negative", v))
			}
		default:
			out = append(out, fail(chk006, p, "/death_roll_count", "death_roll_count must be an integer, got %v", v))
		}
		w, ok := pools[str(p.Data, "quality_pool_ref")]
		if !ok {
			continue
		}
		for _, raw := range filters[str(p.Data, "template_filter")] {
			cp, _ := raw.(map[string]any)
			if rs := ranks[rowID(p)]; len(rs) > 0 && !slices.Contains(rs, str(cp, "rank")) {
				continue
			}
			out = append(out, filteredSum(p, w, cp, order)...)
		}
	}
	return out
}

func filteredSum(p gamedata.Row, w, cp map[string]any, order []string) []Finding {
	maxQ := str(cp, "max_quality_id")
	top := slices.Index(order, maxQ)
	var sum int64
	for i, q := range order {
		if i <= top {
			v, _ := w[q].(int64)
			sum += v
		}
	}
	if sum > 0 {
		return nil
	}
	return []Finding{fail(chk006, p, "/quality_pool_ref", "loot profile %s: pool %s has no weight at or below %s after the %s/%s cap",
		rowID(p), str(p.Data, "quality_pool_ref"), maxQ, str(cp, "rank"), str(cp, "cave_tier_lo"))}
}

var (
	configVersionRE = regexp.MustCompile(`^CV-[0-9]{8}-[0-9]{2}$`)
	hashRE          = regexp.MustCompile(`^[0-9a-f]{64}$`)
	changeIDRE      = regexp.MustCompile(`^CHG-[A-Za-z0-9-]+$`)
	validationIDRE  = regexp.MustCompile(`^VAL-([0-9a-f]{12})-[0-9]{8}T[0-9]{6}Z$`)
)

// checkIdentity is CFG-CHK-013 (data/README.md §7). In development it only
// notes the development snapshot; in release mode the hash, version, change
// id, approvals and (unless shj-cfg is issuing it) validation id must be
// present and consistent.
func checkIdentity(c *Context) []Finding {
	id := c.Snap.Identity()
	row := gamedata.Row{File: "release.yaml"}
	if !c.Release && !id.Release {
		f := fail(chk013, row, "", "development snapshot %s (no release.yaml): identity not enforced", id.ConfigVersion)
		f.Blocking = false
		return []Finding{f}
	}
	var out []Finding
	bad := func(field, format string, args ...any) {
		out = append(out, fail(chk013, row, "/"+field, format, args...))
	}
	if !hashRE.MatchString(id.ConfigHash) {
		bad("config_hash", "config_hash missing or not 64 hex digits")
	}
	if !configVersionRE.MatchString(id.ConfigVersion) {
		bad("config_version", "config_version %q is not CV-YYYYMMDD-NN", id.ConfigVersion)
	}
	if !changeIDRE.MatchString(id.ChangeID) {
		bad("change_id", "change_id %q missing or not CHG-…", id.ChangeID)
	}
	out = append(out, checkApprovals(row, id)...)
	switch m := validationIDRE.FindStringSubmatch(id.ValidationID); {
	case id.ValidationID == "" && c.IssuingValidation:
	case id.ValidationID == "":
		bad("validation_id", "validation_id missing")
	case m == nil:
		bad("validation_id", "validation_id %q is not VAL-<hash12>-<YYYYMMDDTHHMMSSZ>", id.ValidationID)
	case len(id.ConfigHash) < 12 || m[1] != id.ConfigHash[:12]:
		bad("validation_id", "validation_id %s was issued for another config_hash", id.ValidationID)
	}
	return out
}

// checkParamOnly is CFG-CHK-016 (data/README.md §6 steps 2, 3, 5): the
// param-only tables hold no numeric literal, their references resolve, and a
// row with param_version refers to that one set only.
func checkParamOnly(c *Context) []Finding {
	var out []Finding
	for _, name := range c.Snap.Tables() {
		tb, ok := c.Schemas.Table(name)
		if !ok || !tb.ParamOnly() {
			continue
		}
		for _, r := range c.Snap.TableRows(name) {
			for _, p := range tb.NumericLiterals(r.Data) {
				out = append(out, fail(chk016, r, p, "param-only table %s: numeric literal, write a param: reference", name))
			}
		}
	}
	out = append(out, c.paramRefs(chk016, true)...)
	for _, u := range c.Snap.ParamUses() {
		tb, ok := c.Schemas.Table(u.Table)
		if !ok || !tb.ParamOnly() {
			continue
		}
		pv := c.paramVersion(u.Table, u.Row)
		if set, _, err := gamedata.SplitParamRef(u.Ref); err == nil && pv != "" && set != pv {
			out = append(out, fail(chk016, gamedata.Row{File: u.File, Data: map[string]any{"id": u.Row}}, u.Path,
				"%s refers to %s, but the row's param_version is %s", u.Ref, set, pv))
		}
	}
	return out
}

func (c *Context) paramVersion(table, row string) string {
	for _, r := range c.Snap.TableRows(table) {
		if rowID(r) == row {
			return str(r.Data, "param_version")
		}
	}
	return ""
}

// checkPoolCoverage is CFG-CHK-020: one quality pool row per required source
// type; the affix count and tier tables cover every quality; every slot has
// at least one legal affix family.
func checkPoolCoverage(c *Context) []Finding {
	var out []Finding
	if c.loaded("loot/quality_pools") {
		n := map[string]int{}
		for _, r := range c.rows("loot/quality_pools") {
			n[str(r.Data, "pool_source")]++
		}
		for _, st := range c.Targets.QualityPoolSourceTypes {
			switch n[st] {
			case 1:
			case 0:
				out = append(out, failTable(chk020, "loot/quality_pools", "source type %s missing", st))
			default:
				out = append(out, failTable(chk020, "loot/quality_pools", "source type %s has %d rows", st, n[st]))
			}
		}
		for _, st := range sortedKeys(n) {
			if !slices.Contains(c.Targets.QualityPoolSourceTypes, st) {
				out = append(out, failTable(chk020, "loot/quality_pools", "source type %s is not one of %v", st, c.Targets.QualityPoolSourceTypes))
			}
		}
	}
	for _, r := range c.rows("affix/affix_roll_tables") {
		for _, t := range []string{"affix_count_table", "affix_tier_table"} {
			have := map[string]int{}
			for _, e := range list(r.Data, t) {
				m, _ := e.(map[string]any)
				have[str(m, "quality_id")]++
			}
			for _, q := range c.qualityOrder() {
				if have[q] != 1 {
					out = append(out, fail(chk020, r, "/"+t, "%s has %d rows for quality %s, want 1", t, have[q], q))
				}
			}
		}
	}
	if c.loaded("affix/affixes") && c.loaded("item/slots") {
		legal := map[string]bool{}
		for _, a := range c.rows("affix/affixes") {
			for _, s := range strs(list(a.Data, "eligible_slots")) {
				legal[s] = true
			}
		}
		for _, s := range c.rows("item/slots") {
			if id := str(s.Data, "slot_id"); !legal[id] {
				out = append(out, fail(chk020, s, "", "slot %s has no legal affix family", id))
			}
		}
	}
	return out
}

// checkProduction is CFG-CHK-021.
func checkProduction(c *Context) []Finding {
	var out []Finding
	expect := func(table, field string, want any) {
		for _, r := range c.rows(table) {
			if got := r.Data[field]; got != want {
				out = append(out, fail(chk021, r, "/"+field, "%s must be %v, got %v", field, want, got))
			}
		}
	}
	expect("prod/inherit_rules", "direction", "SAME_OR_UP")
	expect("prod/craft_recipes", "output_node", "MIN_INPUT")
	expect("prod/salvage_rules", "entitlement_output", int64(0))
	for _, r := range c.rows("loot/loot_profiles") {
		if b := str(obj(r.Data, "party_scale"), "basis"); b != "ELIGIBLE_COUNT" {
			out = append(out, fail(chk021, r, "/party_scale/basis", "loot profile %s scales by %q, must be ELIGIBLE_COUNT", rowID(r), b))
		}
	}
	return out
}

// checkAccounts is CFG-CHK-023: offline meditation, catch-up and the monthly
// pass bonus each book to their own account and no other source uses them.
func checkAccounts(c *Context) []Finding {
	a := c.Targets.Accounts
	reserved := []string{a.Offline, a.Catchup, a.Pass}
	var out []Finding
	for _, r := range c.rows("realm/cultivation_sources") {
		b := str(r.Data, "budget_id")
		if str(r.Data, "source_id") == "OFFLINE" {
			om := obj(r.Data, "offline_meditation")
			if b != a.Offline || str(om, "budget_id") != a.Offline {
				out = append(out, fail(chk023, r, "/offline_meditation/budget_id", "offline meditation of %s must book to %s (got %s, %s)", rowID(r), a.Offline, b, str(om, "budget_id")))
			}
			if om["catchup_applies"] != false {
				out = append(out, fail(chk023, r, "/offline_meditation/catchup_applies", "catch-up must not apply to offline meditation"))
			}
			continue
		}
		if slices.Contains(reserved, b) {
			out = append(out, fail(chk023, r, "/budget_id", "source %s books to %s, an account reserved for its own bonus", rowID(r), b))
		}
	}
	for _, r := range c.rows("realm/catchup") {
		if b := str(r.Data, "budget_id"); b != a.Catchup {
			out = append(out, fail(chk023, r, "/budget_id", "catch-up must book to %s, got %s", a.Catchup, b))
		}
		ex := strs(list(r.Data, "excludes"))
		if !slices.Contains(ex, "MEDITATION") || !slices.Contains(ex, "OFFLINE") || r.Data["counts_in_social_budget"] != false {
			out = append(out, fail(chk023, r, "/excludes", "catch-up must exclude MEDITATION and OFFLINE and stay out of the social budget"))
		}
	}
	for _, r := range c.rows("commerce/monthly_pass") {
		if b := str(obj(r.Data, "cultivation_bonus"), "budget_id"); b != a.Pass {
			out = append(out, fail(chk023, r, "/cultivation_bonus/budget_id", "monthly pass cultivation bonus must book to %s, got %s", a.Pass, b))
		}
	}
	return out
}

// checkValuation is CFG-CHK-024.
func checkValuation(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("eco/valuation_rules") {
		have := map[string]bool{}
		for _, e := range list(r.Data, "system_min_table") {
			m, _ := e.(map[string]any)
			have[str(m, "asset_type")+"/"+str(m, "quality_id")] = true
		}
		for _, at := range c.Targets.ValuationAssetTypes {
			for _, q := range c.qualityOrder() {
				if !have[at+"/"+q] {
					out = append(out, fail(chk024, r, "/system_min_table", "system_min_table missing %s/%s", at, q))
				}
			}
		}
		ota := obj(r.Data, "off_table_action")
		for _, k := range []string{"direct_trade", "non_depositor_warehouse_withdraw"} {
			if v := str(ota, k); v != "DENY" {
				out = append(out, fail(chk024, r, "/off_table_action/"+k, "off-table assets: %s must be DENY, got %q", k, v))
			}
		}
	}
	return out
}

// checkTriggerCycle builds the derived-trigger graph from skill/effects and
// asks combat.ValidateTriggerGraph (P0-A06) whether a chain reaches itself.
// An effect with a trigger fires on trigger.event; a damage effect that may
// trigger again (can_trigger) emits HIT, TAKE_HIT and KILL, and CRIT when it
// can crit (02_requirements/05§8: derived effects trigger nothing unless
// can_trigger).
func checkTriggerCycle(c *Context) []Finding {
	var ts []combat.Trigger
	for _, r := range c.rows("skill/effects") {
		tr := obj(r.Data, "trigger")
		if tr == nil {
			continue
		}
		t := combat.Trigger{ID: rowID(r), Source: rowID(r), On: str(tr, "event"), EffectID: rowID(r)}
		if str(r.Data, "effect_kind") == "DAMAGE" && r.Data["can_trigger"] == true {
			t.Emits = []string{combat.TriggerOnHit, combat.TriggerOnTakeHit, combat.TriggerOnKill}
			if r.Data["can_crit"] == true {
				t.Emits = append(t.Emits, combat.TriggerOnCrit)
			}
		}
		ts = append(ts, t)
	}
	if err := combat.ValidateTriggerGraph(combat.Params{}, ts); err != nil {
		return []Finding{failTable(ExtraTriggerCycle, "skill/effects", "%v", err)}
	}
	return nil
}

// checkSafety checks every number in the tables and parameter sets against
// num.SafeMagnitude (CBT-B08); metres are checked as millimetres.
func checkSafety(c *Context) []Finding {
	var out []Finding
	for _, name := range c.Snap.Tables() {
		for _, r := range c.Snap.TableRows(name) {
			for _, p := range unsafeValues(r.Data, "") {
				out = append(out, fail(ExtraSafety, r, p, "value exceeds the safety threshold %d", num.SafeMagnitude))
			}
		}
	}
	for _, id := range c.Snap.ParamSetIDs() {
		ps, _ := c.Snap.ParamSet(id)
		for k, p := range ps.Params {
			for _, path := range unsafeValues(p.Value, "/params/"+k) {
				out = append(out, fail(ExtraSafety, gamedata.Row{File: ps.File}, path, "value exceeds the safety threshold %d", num.SafeMagnitude))
			}
		}
	}
	return out
}

func unsafeValues(v any, at string) []string {
	switch x := v.(type) {
	case int64:
		if num.CheckSafe(x) != nil {
			return []string{at}
		}
	case yamlx.Decimal:
		whole, _, _ := strings.Cut(strings.TrimPrefix(string(x), "-"), ".")
		n, err := strconv.ParseInt(whole, 10, 64)
		if err != nil {
			return []string{at}
		}
		if _, err := num.SafeMul(n, 1000); err != nil {
			return []string{at}
		}
	case map[string]any:
		var out []string
		for _, k := range sortedKeys(x) {
			out = append(out, unsafeValues(x[k], at+"/"+k)...)
		}
		return out
	case []any:
		var out []string
		for i, e := range x {
			out = append(out, unsafeValues(e, fmt.Sprintf("%s/%d", at, i))...)
		}
		return out
	}
	return nil
}

var changeLevels = []string{"C0", "C1", "C2", "C3", "C4"}

// checkApprovals is the approval part of CFG-CHK-013: change_levels lists
// C0–C4, and a release with C3 or C4 needs at least two approval_ids
// (06_data/04§13, DEC-2026-081).
func checkApprovals(row gamedata.Row, id gamedata.Identity) []Finding {
	var out []Finding
	need := 1
	if len(id.ChangeLevels) == 0 {
		out = append(out, fail(chk013, row, "/change_levels", "change_levels missing: list the change levels C0–C4 of this release"))
	}
	for _, l := range id.ChangeLevels {
		switch {
		case !slices.Contains(changeLevels, l):
			out = append(out, fail(chk013, row, "/change_levels", "change level %q is not one of %v", l, changeLevels))
		case l == "C3" || l == "C4":
			need = 2
		}
	}
	if len(id.ApprovalIDs) < need {
		out = append(out, fail(chk013, row, "/approval_ids", "%d approval_ids, a release with change levels %v needs at least %d", len(id.ApprovalIDs), id.ChangeLevels, need))
	}
	return out
}

// checkStatusStacks is CFG-X-STATUS-STACKS: every skill/status row with
// stack_rule=LAYERS gives max_stacks. Rows whose source text has no limit
// (Targets.StatusStackLimitPending, ISS-113) only warn. A HIGHEST status may
// not keep through a map change (highestKeep).
func checkStatusStacks(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("skill/status") {
		if f, bad := highestKeep(r); bad {
			out = append(out, f)
		}
		if str(r.Data, "stack_rule") != "LAYERS" {
			continue
		}
		if n, ok := intv(r.Data, "max_stacks"); ok && n >= 1 {
			continue
		}
		f := fail(ExtraStatusStacks, r, "/max_stacks", "LAYERS status %s has no max_stacks", rowID(r))
		if slices.Contains(c.Targets.StatusStackLimitPending, rowID(r)) {
			f.Blocking = false
			f.Message += " (source text gives no limit yet, ISS-113)"
		}
		out = append(out, f)
	}
	return out
}

// highestKeep refuses a HIGHEST status kept through a map change (ISS-273②,
// 总指挥裁决 2026-12-08): the world keeps one instance per source but carries
// only the effective one through a map change and the save, so until the
// weaker ones are carried too no HIGHEST status may say KEEP.
func highestKeep(r gamedata.Row) (Finding, bool) {
	if str(r.Data, "stack_rule") != "HIGHEST" {
		return Finding{}, false
	}
	dm, _ := r.Data["death_map_change"].(map[string]any)
	if str(dm, "on_map_change") != "KEEP" {
		return Finding{}, false
	}
	return fail(ExtraStatusStacks, r, "/death_map_change/on_map_change",
		"HIGHEST status %s has on_map_change KEEP; the weaker sources' instances are not carried through a map change yet (ISS-273②)", rowID(r)), true
}

// checkMaxTargets is CFG-X-SKILL-MAX-TARGETS (DEC-2026-091): an area skill
// (shape other than NONE and SINGLE) must give max_targets.
func checkMaxTargets(c *Context) []Finding {
	var out []Finding
	for _, r := range c.rows("skill/skills") {
		shape := str(r.Data, "shape")
		if shape == "" || shape == "NONE" || shape == "SINGLE" {
			continue
		}
		if n, ok := intv(r.Data, "max_targets"); ok && n >= 1 {
			continue
		}
		out = append(out, fail(ExtraMaxTargets, r, "/max_targets", "area skill %s (shape %s) has no max_targets", rowID(r), shape))
	}
	return out
}
