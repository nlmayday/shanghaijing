package bind

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// rRatioScale is the x-scale of realms.r_ratio_fp (1000000 = 1).
const rRatioScale = 1_000_000

// Rounding points that DEC-2026-078 fixes and the tables have no rounding
// field for: the bare split rounds half up; the manual switch fee is
// ceil(600×15/60×r).
const (
	bareRounding   = num.HalfUp
	switchRounding = num.Ceil
)

// bindRealm reads realm_nodes, realms, base_stats, cultivation_sources,
// catchup, auto_battle_rules and the manual switch rule.
func bindRealm(c *bctx) (realm.Params, error) {
	p := realm.Params{FormulaVersion: tableVersion(c.src, "realm/realm_nodes")}
	perRealm := map[string]int{}
	for _, row := range rowsByInt(c.src, "realm/realm_nodes", "node_id") {
		n := realm.NodeRow{
			Node: build.Node(intOf(row, "node_id")), Realm: build.RealmID(asString(row["realm_id"])), Stage: int(intOf(row, "stage_index")),
			CultivationRequired: intOf(row, "cultivation_required"),
			Attack:              intOf(row, "base_attack"), HP: intOf(row, "base_hp"), Defense: intOf(row, "base_defense"), K: intOf(row, "K"),
		}
		perRealm[string(n.Realm)]++
		p.Nodes = append(p.Nodes, n)
	}
	for _, row := range rowsByInt(c.src, "realm/realms", "realm_order") {
		rad, err := radicandOf(intOf(row, "r_ratio_fp"))
		if err != nil {
			return p, fmt.Errorf("realm/realms %s: %w", asString(row["id"]), err)
		}
		id := asString(row["realm_id"])
		p.Realms = append(p.Realms, realm.RealmRow{
			Realm: build.RealmID(id), Order: int(intOf(row, "realm_order")), Radicand: rad,
			StdCultivationPerHour: intOf(row, "std_cultivation_per_hour"), NormalKillCultivation: intOf(row, "normal_kill_cultivation"),
		})
		if p.NodesPerRealm == 0 {
			p.NodesPerRealm = perRealm[id]
		} else if perRealm[id] != p.NodesPerRealm {
			return p, fmt.Errorf("realm/realm_nodes: realm %s has %d nodes, others %d", id, perRealm[id], p.NodesPerRealm)
		}
	}
	if err := bindClassBase(c, &p); err != nil {
		return p, err
	}
	cult, err := bindCultivation(c)
	p.Cultivation = cult
	return p, err
}

// radicandOf recovers the exact radicand of r = sqrt(radicand) from the
// six-decimal r_ratio_fp: round(r²) must be one of the five radicands.
func radicandOf(rfp int64) (num.RealmRadicand, error) {
	sq := rfp * rfp
	const scale2 = int64(rRatioScale) * rRatioScale
	return num.NewRealmRadicand((sq + scale2/2) / scale2)
}

func bindClassBase(c *bctx, p *realm.Params) error {
	rows := c.src.ActiveRows("class/base_stats")
	if len(rows) == 0 {
		return fmt.Errorf("class/base_stats: no rows")
	}
	for _, row := range rows {
		p.Classes = append(p.Classes, realm.ClassBase{
			Class: build.ClassID(asString(row["class_id"])), HPRatio: num.RatioFP(intOf(row, "hp_ratio_fp")),
			AttackRatio: num.RatioFP(intOf(row, "attack_ratio_fp")), DefenseRatio: num.RatioFP(intOf(row, "defense_ratio_fp")),
			BaseMP: intOf(row, "base_mp"), MoveSpeedRatio: num.RatioFP(intOf(row, "move_speed_ratio_fp")),
		})
	}
	r := rowReader{res: Resolver{Src: c.src}, row: rows[0]}
	p.BareShare = realm.BareShare{
		Attack:  num.BPS(r.ref("bare_attack_share_bps_ref")),
		HP:      num.BPS(r.ref("bare_hp_share_bps_ref")),
		Defense: num.BPS(r.ref("bare_defense_share_bps_ref")),
	}
	p.BaseMoveSpeed = r.ref("base_move_speed_mm_s_ref")
	p.BareRounding = bareRounding
	return r.err
}

// cultivation source IDs of cultivation_sources (06_data/04 §5.5).
const (
	srcKill    = "KILL"
	srcQuest   = "QUEST"
	srcOffline = "OFFLINE"
	srcAuto    = "AUTO"
)

func bindCultivation(c *bctx) (realm.CultivationParams, error) {
	var out realm.CultivationParams
	kill, err := rowWhere(c.src, "realm/cultivation_sources", "source_id", srcKill)
	if err != nil {
		return out, err
	}
	kr := rowReader{res: Resolver{Src: c.src}, row: kill}
	rateRef := kr.refStr("rate_ref")
	out.KillsPerStdHour = kr.intRef(kr.sibling(rateRef, "kills_per_std_hour"))
	out.NormalKillShare = num.BPS(kr.intRef(kr.sibling(rateRef, "normal_kill_share")))

	cu, err := oneRow(c.src, "realm/catchup")
	if err != nil {
		return out, err
	}
	cr := rowReader{res: Resolver{Src: c.src}, row: cu}
	mode, err := num.ParseRounding(lowerRounding(cr.str("formula_ref", "rounding")))
	if err != nil {
		return out, fmt.Errorf("realm/catchup formula_ref: %w", err)
	}
	out.Rounding = mode
	cset := cr.refStr("active_character_def_ref")
	out.Catchup = realm.CatchupParams{
		PerNode:     num.BPS(cr.intRef(cr.sibling(cset, "per_node_bonus"))),
		Cap:         num.BPS(cr.intRef(cr.sibling(cset, "bonus_cap"))),
		MinNodeDiff: int(cr.intRef(cr.sibling(cset, "min_node_diff"))),
	}
	// CULT-PASS: the monthly pass cultivation multiplier (00 §3.3; DEC-2026-016).
	pass, err := oneRow(c.src, "commerce/monthly_pass")
	if err != nil {
		return out, err
	}
	pr := rowReader{res: Resolver{Src: c.src}, row: pass}
	out.PassMultiplier = num.RatioFP(pr.ref("cultivation_bonus", "multiplier_fp_ref"))
	if pr.err != nil {
		return out, fmt.Errorf("commerce/monthly_pass: %w", pr.err)
	}

	if err := bindOffline(c, &out); err != nil {
		return out, err
	}
	if err := bindAuto(c, &out); err != nil {
		return out, err
	}
	if err := bindSwitch(c, &out); err != nil {
		return out, err
	}
	if err := bindAccounts(c, &out, kill, cu); err != nil {
		return out, err
	}
	return out, kr.err
}

func lowerRounding(s string) string {
	switch s {
	case "FLOOR":
		return "floor"
	case "CEIL":
		return "ceil"
	case "ROUND_HALF_UP":
		return "round_half_up"
	case "BANKERS":
		return "bankers"
	}
	return s
}

func bindOffline(c *bctx, out *realm.CultivationParams) error {
	row, err := rowWhere(c.src, "realm/cultivation_sources", "source_id", srcOffline)
	if err != nil {
		return err
	}
	r := rowReader{res: Resolver{Src: c.src}, row: row}
	out.Offline = realm.OfflineParams{
		Rate:            num.BPS(r.ref("offline_meditation", "rate_ref")),
		DailyCapStd:     num.Millis(r.millisRef(r.refStr("offline_meditation", "daily_cap_std_hours_ref"))),
		PassDailyCapStd: num.Millis(r.millisRef(r.refStr("offline_meditation", "pass_daily_cap_std_hours_ref"))),
	}
	return r.err
}

func bindAuto(c *bctx, out *realm.CultivationParams) error {
	row, err := oneRow(c.src, "realm/auto_battle_rules")
	if err != nil {
		return err
	}
	r := rowReader{res: Resolver{Src: c.src}, row: row}
	spirit, material := r.ref("spirit_rate_ref"), r.ref("material_rate_ref")
	if r.err == nil && spirit != material {
		return fmt.Errorf("realm/auto_battle_rules: spirit rate %d and material rate %d differ; realm.AutoBattleParams has one rate", spirit, material)
	}
	out.Auto = realm.AutoBattleParams{
		DailyBudget:   num.Millis(r.millisRef(r.refStr("account_daily_budget_ref"))),
		Tick:          num.Millis(r.millisRef(r.refStr("settlement_tick_ref"))),
		Cultivation:   num.BPS(r.ref("cultivation_rate_ref")),
		StoneMaterial: num.BPS(spirit),
		EquipDraw:     num.BPS(r.ref("equipment_roll_rate_ref")),
	}
	return r.err
}

// bindSwitch reads the manual switch rule (skill/manuals.switch_rule): the fee
// is cost minutes of the standard normal-grinding spirit stone.
func bindSwitch(c *bctx, out *realm.CultivationParams) error {
	rows := c.src.ActiveRows("skill/manuals")
	if len(rows) == 0 {
		return fmt.Errorf("skill/manuals: no rows")
	}
	r := rowReader{res: Resolver{Src: c.src}, row: rows[0]}
	costRef := r.refStr("switch_rule", "cost_ref")
	minutes := r.millisRef(costRef) / msPerMinute
	out.Switch = realm.SwitchParams{
		StdStonePerHour: r.intRef(r.sibling(costRef, "switch_rule.std_stone_per_hour")),
		Minutes:         minutes,
		Cooldown:        num.Millis(r.millisRef(r.refStr("switch_rule", "cooldown_ms_ref"))),
		Rounding:        switchRounding,
	}
	return r.err
}

func bindAccounts(c *bctx, out *realm.CultivationParams, kill, catchup map[string]any) error {
	budget := func(src string) (realm.AccountID, error) {
		row, err := rowWhere(c.src, "realm/cultivation_sources", "source_id", src)
		if err != nil {
			return "", err
		}
		return realm.AccountID(asString(row["budget_id"])), nil
	}
	var err error
	a := &out.Accounts
	if a.Kill, err = budget(srcKill); err != nil {
		return err
	}
	if a.Quest, err = budget(srcQuest); err != nil {
		return err
	}
	if a.Offline, err = budget(srcOffline); err != nil {
		return err
	}
	if a.Auto, err = budget(srcAuto); err != nil {
		return err
	}
	a.Catchup = realm.AccountID(asString(catchup["budget_id"]))
	// The kill source lists its multiplier zones: the catchup account and
	// the monthly pass account.
	for _, m := range asList(kill["multipliers"]) {
		if id := realm.AccountID(asString(m)); id != a.Catchup {
			a.Pass = id
		}
	}
	return nil
}
