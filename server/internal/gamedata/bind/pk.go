package bind

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/pk"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// Names pk uses to recognise wild souls and equipped slots: the wild source
// category of soul_quality_rules and the two equipped_slot values of soul
// instances (02_requirements/08 §3, §10).
const (
	pkBuildSlot = "BUILD"
	pkNatalSlot = "NATAL"
)

// Scene types of pk/scene_rules and what each implies (02_requirements/12
// §4–§6): sin only where attacks are freely allowed outside caves, red-name
// risk on the same field scenes, cave risk in the four cave tiers.
var caveScenes = map[string]string{"CAVE_HUANG": "HUANG", "CAVE_XUAN": "XUAN", "CAVE_DI": "DI", "CAVE_TIAN": "TIAN"}

func bindPK(c *bctx) (pk.Params, error) {
	row, err := oneRow(c.src, "pk/sin_rules")
	if err != nil {
		return pk.Params{}, err
	}
	r := rowReader{res: Resolver{Src: c.src}, row: row}
	gap := asMap(r.value(r.refStr("realm_gap_multiplier_ref")))
	step, _ := gap["step"].(int64)
	capv, _ := gap["cap"].(int64)
	intervalRef := r.refStr("decay", "interval_ms_ref")
	p := pk.Params{
		FormulaVersion: tableVersion(c.src, "pk/sin_rules"),
		AttackPoints:   r.ref("attack_points_ref"),
		AttackWindow:   num.Millis(r.millisRef(r.refStr("attack_repeat_window_ms_ref"))),
		KillPoints:     r.ref("kill_points_ref"),
		RealmGapStep:   num.BPS(step), RealmGapCap: num.BPS(capv),
		Decay: pk.DecayRule{
			Interval:   num.Millis(r.millisRef(intervalRef)),
			Quiet:      num.Millis(r.millisRef(r.sibling(intervalRef, "decay.quiet_ms"))),
			Amount:     r.ref("decay", "amount_ref"),
			DailyCap:   r.ref("decay", "daily_cap_ref"),
			HuntAmount: r.ref("hunt_task_reduction", "amount_ref"),
			HuntDaily:  int(r.ref("hunt_task_reduction", "daily_count_ref")),
		},
		WildCategory: string(soul.CategoryWild), BuildSlot: pkBuildSlot, NatalSlot: pkNatalSlot,
	}
	for _, raw := range asList(row["tiers"]) {
		t := asMap(raw)
		tr := rowReader{res: r.res, row: t}
		p.Tiers = append(p.Tiers, pk.SinTier{Min: tr.ref("min_sin_ref"), Status: asString(t["status"]),
			Penalty: num.BPS(tr.ref("spirit_penalty_bps_ref")), CapUnits: tr.ref("penalty_cap_ref"), SoulDrop: num.BPS(tr.ref("soul_drop_rate_ref"))})
		if tr.err != nil {
			return p, tr.err
		}
	}
	for _, rr := range rowsByInt(c.src, "realm/realms", "realm_order") {
		rad, err := radicandOf(intOf(rr, "r_ratio_fp"))
		if err != nil {
			return p, fmt.Errorf("realm/realms: %w", err)
		}
		p.Realms = append(p.Realms, pk.RealmRule{Realm: build.RealmID(asString(rr["realm_id"])), Order: int(intOf(rr, "realm_order")), Radicand: rad})
	}
	p.Scenes = pkScenes(c)
	caves, err := pkCaves(c)
	if err != nil {
		return p, err
	}
	p.Caves = caves
	return p, r.err
}

func pkScenes(c *bctx) []pk.SceneRule {
	rows := c.src.ActiveRows("pk/scene_rules")
	if len(rows) == 0 {
		c.gap("pk/scene_rules 全部为草稿（不进运行快照）：pk.Scenes 为空，风险结算接口按场景取不到规则")
	}
	var out []pk.SceneRule
	for _, s := range rows {
		st := asString(s["scene_type"])
		_, cave := caveScenes[st]
		free := asString(s["attack_permission"]) == "ALLOWED"
		out = append(out, pk.SceneRule{Scene: pk.Scene(st), Sin: free && !cave, RedNameRisk: free && !cave, CaveRisk: cave})
	}
	return out
}
