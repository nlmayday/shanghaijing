"""P0-D10 second batch: build tables, spawn groups, monthly pass.

Run: python3 tools/datagen/d10b.py   (SHJ_CONFIG_DIR overrides the output dir)
Every value carries its source section in a comment; sections are relative to
the design directory (02_requirements/<n>, 00 = master numeric table).
"""
import os
import sys

sys.path.insert(0, os.path.dirname(__file__))
from common import params, table  # noqa: E402

CHANGE = "CHG-P0-D10B"
BUILDS = "combat/builds"


def loc(*parts: str) -> str:
    return "loc." + ".".join(parts)


def keyed(id_: str, **fields) -> dict:
    """Row with its id and display key first."""
    return {"id": id_, "display_name_key": loc("combat", "builds", id_), **fields}


# ---------------------------------------------------------------- bands
# 23§3 four-band table; 00§5 for G1 to G3 hour targets.
def soul(natal, count, quality=None, wild=None, distinct=False, match=None, loop=False):
    s = {"natal_required": natal, "min_equipped_count": count, "min_quality_souls": quality or [],
         "distinct_active_required": distinct, "function_loop_required": loop}
    if wild:
        s["wild_quality_required"] = wild
    if match:
        s["functional_match_count"] = match
    return s


KEY_SLOTS = ["weapon", "robe", "necklace", "pendant"]  # 23§3 "关键四槽"


def bands() -> list[dict]:
    return [
        keyed("g0", band_id="G0", tier_scope="CURRENT_REALM", required_slot_count=8, wrong_class_weapon_allowed=False,
              teaching_gear_counts=False, min_qualified_affix_count=0, key_slot_ids=KEY_SLOTS, enhance_min_level=0,
              skill_bar_valid_required=False, soul_requirement=soul(True, 1), usage_key=loc("build", "band", "g0", "usage")),
        keyed("g1", band_id="G1", tier_scope="CURRENT_REALM", required_slot_count=8, wrong_class_weapon_allowed=False,
              min_quality_slot_count={"quality_id": "ling", "count": 3}, teaching_gear_counts=True,
              min_qualified_affix_count=3, key_slot_ids=KEY_SLOTS, enhance_min_level=3, skill_bar_valid_required=True,
              soul_requirement=soul(True, 2, match=1), usage_key=loc("build", "band", "g1", "usage")),
        keyed("g2", band_id="G2", judge_realm_id="jindan", tier_scope="JUDGE_REALM", required_slot_count=8,
              wrong_class_weapon_allowed=False, min_quality_slot_count={"quality_id": "bao", "count": 5},
              teaching_gear_counts=False, set_requirement="LEGAL_4_SET_OR_EQUIVALENT", min_true_set_pieces=1,  # DEC-2026-097 (was 2)
              min_qualified_affix_count=12, key_slot_ids=KEY_SLOTS, enhance_min_level=10, skill_bar_valid_required=True,
              soul_requirement=soul(True, 3, quality=[{"quality_id": "bao", "min_count": 2}], distinct=True),
              usage_key=loc("build", "band", "g2", "usage")),
        keyed("g3", band_id="G3", judge_realm_id="huashen", tier_scope="JUDGE_REALM", required_slot_count=8,
              wrong_class_weapon_allowed=False, teaching_gear_counts=False,
              set_requirement="CLASS_6_SET_OR_MIXED_4_3_4_2", min_true_set_pieces=4, min_qualified_affix_count=16,
              key_slot_ids=KEY_SLOTS, key_slot_min_aptitude_bps=12000, enhance_min_level=12,
              skill_bar_valid_required=True,
              soul_requirement=soul(True, 3, quality=[{"quality_id": "bao", "min_count": 3}],
                                    wild={"quality_id": "xian", "min_count": 1}, distinct=True, loop=True),
              usage_key=loc("build", "band", "g3", "usage")),
    ]


# ---------------------------------------------------------------- roles (23§4.2)
ROLE_WEIGHTS = {  # dps, ehp, recovery, control, mobility in bps
    "DPS": (4500, 2000, 1000, 1000, 1500),
    "TANK": (2000, 4000, 1500, 1500, 1000),
    "HEAL": (2500, 2000, 3500, 1000, 1000),
    "CONTROL": (3500, 1500, 1000, 2000, 2000),
}


def roles() -> list[dict]:
    names = ("dps", "ehp", "recovery", "control", "mobility")
    return [keyed(r.lower(), role_id=r, weights_bps=dict(zip(names, w))) for r, w in ROLE_WEIGHTS.items()]


# ---------------------------------------------------------------- builds (23§5, role from 23§6)
# (manual, class, role, skills, alternates[(skill, replaces, scene)], plans, priority, pvp_adds, souls)
def plan(scene, sets, prefs):
    return {"scene_tag": scene, "set_pieces": [{"set_id": s, "piece_count": n} for s, n in sets],
            "slot_preferences": [{"slot_id": slot, "unique_ids": u, "affix_ids": a} for slot, u, a in prefs]}


BUILDS_TABLE = [
    ("qmj_sha", "qmj", "DPS", ["qmj_a1", "qmj_a2", "qmj_s1"], [],
     [plan("GENERAL", [("set_qm", 6)], [("ring", ["uni_ring_thunder"], ["aff_crit"]), ("pendant", ["uni_jade_dragon"], [])]),
      plan("PVP", [("set_qm", 6)], [("ring", ["uni_ring_thunder"], ["aff_crit"]), ("pendant", ["uni_jade_heart"], [])])],
     [["aff_atk", "aff_flat_pen", "aff_percent_pen"], ["aff_crit"], ["aff_crit_dmg"], ["aff_atk_speed"]],
     ["aff_tenacity"], (["qiongqi"], "kuiniu", "yinglong")),
    ("qmj_qing", "qmj", "DPS", ["qmj_a1", "qmj_a3", "qmj_q1"], [],
     [plan("FARM", [("set_qm", 4), ("set_tr", 4)], []),
      plan("BOSS", [("set_qm", 6)], [("pendant", [], ["aff_def"])])],
     [["aff_atk_speed"], ["aff_atk"], ["aff_normal_dmg", "aff_elite_dmg"], ["aff_mp_regen"], ["aff_move"]],
     [], (["qiongqi"], "yinglong", "jiuwei")),
    ("zyw_jin", "zyw", "TANK", ["zyw_a2", "zyw_a1", "zyw_j1"], [("zyw_j2", "zyw_a1", "GENERAL")],
     [plan("GENERAL", [("set_zy", 6)], [("pendant", ["uni_jade_heart"], [])])],
     [["aff_hp"], ["aff_def"], ["aff_anti_crit"], ["aff_tenacity"], ["aff_shield"]],
     [], (["xuanwu"], "taotie", "kuiniu")),
    ("zyw_xue", "zyw", "TANK", ["zyw_a3", "zyw_x1", "zyw_x2"], [],
     [plan("GENERAL", [("set_zy", 4), ("set_gd", 3)], []), plan("BOSS", [("set_zy", 6)], [])],
     [["aff_hp", "aff_atk"], ["aff_tenacity"], ["aff_def"], ["aff_crit"]],
     [], (["xuanwu"], "qiongqi", "kuiniu")),
    ("bcd_du", "bcd", "HEAL", ["bcd_a1", "bcd_a3", "bcd_d1"], [],
     [plan("GENERAL", [("set_bc", 6)], [("ring", [], ["aff_normal_dmg", "aff_elite_dmg", "aff_boss_dmg"]), ("pendant", [], ["aff_mp"])])],
     [["aff_atk"], ["aff_mp_regen"], ["aff_flat_pen", "aff_percent_pen"], ["aff_normal_dmg", "aff_elite_dmg", "aff_boss_dmg"], ["aff_hp"]],
     [], (["jiuwei"], "taotie", "yinglong")),
    ("bcd_hui", "bcd", "HEAL", ["bcd_a2", "bcd_h1", "bcd_h2"], [("bcd_a3", "bcd_h2", "PVP")],
     [plan("GENERAL", [("set_bc", 6)], [("pendant", [], ["aff_heal"])]), plan("PVP", [("set_bc", 4)], [("necklace", [], ["aff_mp_regen"])])],
     [["aff_heal"], ["aff_mp_regen"], ["aff_hp"], ["aff_tenacity"], ["aff_shield"]],
     [], (["jiuwei"], "xuanwu", "taotie")),
    ("wly_qi", "wly", "DPS", ["wly_a1", "wly_q1", "wly_q2"], [],
     [plan("GENERAL", [("set_wl", 6)], [("ring", ["uni_ring_thunder"], []), ("pendant", ["uni_jade_heart"], [])])],
     [["aff_atk"], ["aff_crit"], ["aff_flat_pen", "aff_percent_pen"], ["aff_mp_regen"], ["aff_move"]],
     [], (["qiongqi", "jiuwei"], "kuiniu", "yinglong")),
    ("wly_feng", "wly", "CONTROL", ["wly_a2", "wly_a3", "wly_f1"], [("wly_f2", "wly_f1", "PVP")],
     [plan("PVP", [("set_wl", 4), ("set_gd", 3)], []), plan("GENERAL", [("set_wl", 6)], [("pendant", ["uni_jade_dragon"], [])])],
     [["aff_move", "aff_atk"], ["aff_tenacity"], ["aff_flat_pen", "aff_percent_pen"], ["aff_mp_regen"]],
     [], (["jiuwei"], "yinglong", "kuiniu")),
]


def recommendations() -> list[dict]:
    out = []
    for manual, cls, role, skills, alts, plans, prio, adds, (natal, second, third) in BUILDS_TABLE:
        out.append(keyed(
            manual, class_id=cls, manual_id=manual, role_id=role, skill_ids=skills,
            alternate_skills=[{"skill_id": s, "replaces_skill_id": r, "scene_tag": sc} for s, r, sc in alts],
            gear_plans=plans,
            affix_priority=[{"rank": i + 1, "affix_ids": ids} for i, ids in enumerate(prio)],
            scene_affix_additions=[{"scene_tag": "PVP", "affix_ids": adds}] if adds else [],
            soul_plan={"natal_species_ids": natal, "second_active_species_id": second, "third_passive_species_id": third},
            core_validation_key=loc("build", manual, "core_validation")))
    return out


# ---------------------------------------------------------------- qualified affixes (23§2 definition)
# Families excluded because they have no measurable positive contribution to
# the five metrics: mana pool and potion for everyone, healing amplification
# for output, control and tank builds (tank: DEC-2026-095). Reproduces the
# qingming-shafa counts in 23§3.
EXCLUDED = {"DPS": {"aff_mp", "aff_potion", "aff_heal"}, "TANK": {"aff_mp", "aff_potion", "aff_heal"},
            "HEAL": {"aff_mp", "aff_potion"}, "CONTROL": {"aff_mp", "aff_potion", "aff_heal"}}
METRICS = {  # affix -> metric tags (23§4.1)
    "aff_atk": ["DPS"], "aff_crit": ["DPS"], "aff_crit_dmg": ["DPS"], "aff_atk_speed": ["DPS"], "aff_flat_pen": ["DPS"],
    "aff_percent_pen": ["DPS"], "aff_lifesteal": ["DPS", "RECOVERY"], "aff_normal_dmg": ["DPS"], "aff_elite_dmg": ["DPS"],
    "aff_boss_dmg": ["DPS"], "aff_hp": ["EHP"], "aff_def": ["EHP"], "aff_anti_crit": ["EHP"], "aff_pve_reduce": ["EHP"],
    "aff_low_hp_reduce": ["EHP"], "aff_tenacity": ["EHP", "CONTROL"], "aff_heal": ["RECOVERY"], "aff_shield": ["RECOVERY"],
    "aff_mp_regen": ["RECOVERY"], "aff_move": ["MOBILITY"],
}


def qualified(legal_by_slot: dict[str, list[str]]) -> list[dict]:
    rows = []
    for manual, _cls, role, *_ in BUILDS_TABLE:
        for slot, legal in legal_by_slot.items():
            ids = [a for a in legal if a not in EXCLUDED[role]]
            tags = sorted({t for a in ids for t in METRICS.get(a, [])})
            row = keyed(f"{manual}_{slot}", manual_id=manual, slot_id=slot, scene="BOTH", qualified_affix_ids=ids,
                        metric_tags=tags)
            # All eight manuals are active: the seven derived lists passed the band
            # reverse check (DEC-2026-083, DEC-2026-093; formal TestDEC093QualifiedReverseCheck).
            rows.append(row)
    return rows


# ---------------------------------------------------------------- graduation, sources, ranges
def graduation() -> list[dict]:
    rows = [keyed("g0_enter", band_id="G0", clock_start="ENTER_REALM", p50_effective_min_ref="param:COMBAT-GRADUATION-TARGET-V1/g0.p50",
                  p90_effective_min_ref="param:COMBAT-GRADUATION-TARGET-V1/g0.p90")]
    for realm in ("lianqi", "zhuji", "jindan", "yuanying", "huashen"):
        rows.append(keyed(f"g1_{realm}", band_id="G1", realm_id=realm, clock_start="CURRENT_REALM_STAY",
                          p50_effective_min_ref=f"param:COMBAT-GRADUATION-TARGET-V1/g1.{realm}.p50",
                          p90_effective_min_ref=f"param:COMBAT-GRADUATION-TARGET-V1/g1.{realm}.p90"))
    rows.append(keyed("g2_jindan", band_id="G2", realm_id="jindan", clock_start="SINCE_REALM",
                      p50_effective_min_ref="param:COMBAT-GRADUATION-TARGET-V1/g2.p50",
                      p90_effective_min_ref="param:COMBAT-GRADUATION-TARGET-V1/g2.p90"))
    rows.append(keyed("g3_huashen", band_id="G3", realm_id="huashen", clock_start="ENTER_REALM",
                      p50_effective_min_ref="param:COMBAT-GRADUATION-TARGET-V1/g3.p50",
                      p90_effective_min_ref="param:COMBAT-GRADUATION-TARGET-V1/g3.p90"))
    return rows


GRAD_PARAMS = {  # 00§5 in minutes; G1 P50 2/3/6/8/8 hours, P90 = 2 x P50
    "g0.p50": ("_min", 30), "g0.p90": ("_min", 120),
    "g2.p50": ("_min", 1800), "g2.p90": ("_min", 3600),
    "g3.p50": ("_min", 7200), "g3.p90": ("_min", 14400),
}
for _realm, _hours in zip(("lianqi", "zhuji", "jindan", "yuanying", "huashen"), (2, 3, 6, 8, 8)):
    GRAD_PARAMS[f"g1.{_realm}.p50"] = ("_min", _hours * 60)
    GRAD_PARAMS[f"g1.{_realm}.p90"] = ("_min", _hours * 120)

SHARES = {  # 23§7.4 (min, max) per band G1, G2, G3
    "FIELD": [(4500, 6500), (1000, 2500), (0, 1000)],
    "CAVE_ELITE_REGION_BOSS": [(1000, 2500), (3500, 5000), (3000, 4500)],
    "RAID_WORLD_EVENT": [(0, 500), (1000, 2000), (2500, 4000)],
    "TRADE_CRAFT": [(2000, 3500), (1500, 3000), (1000, 2500)],
}


def sources() -> list[dict]:
    rows = []
    for path, per_band in SHARES.items():
        for band, (lo, hi) in zip(("G1", "G2", "G3"), per_band):
            rows.append(keyed(f"{path.lower()}_{band.lower()}", path_id=path, band_id=band, min_bps=lo, max_bps=hi,
                              measure="TARGET_ASSET_SOURCE_VALUE"))
    return rows


# 23§6 attribute bands, in 1/10000 (fp)
G1_BANDS = {
    "DPS": ((10000, 11200), (9200, 10600), (9000, 10300)),
    "TANK": ((8800, 10000), (11000, 12500), (10800, 12000)),
    "HEAL": ((9000, 10000), (9500, 10800), (9000, 10300)),
    "CONTROL": ((9500, 11000), (9200, 10200), (9000, 10000)),
}


def ranges() -> list[dict]:
    rows = []
    for axis, (lo, hi) in zip(("ATK", "HP", "DEF"), ((8200, 10000), (8200, 10500), (8000, 10500))):
        rows.append(keyed(f"g0_{axis.lower()}", band_id="G0", axis=axis, min_fp=lo, max_fp=hi))
    for role, per_axis in G1_BANDS.items():
        for axis, (lo, hi) in zip(("ATK", "HP", "DEF"), per_axis):
            rows.append(keyed(f"g1_{role.lower()}_{axis.lower()}", band_id="G1", role_id=role, axis=axis, min_fp=lo, max_fp=hi))
    rows.append(keyed("g2_core", band_id="G2", axis="CORE_METRIC_VS_G1", min_fp=11500, max_fp=14500))
    rows.append(keyed("g3_core", band_id="G3", axis="CORE_METRIC_VS_G1", min_fp=14000, max_fp=18000))
    rows.append(keyed("g3_core_pvp", band_id="G3", axis="CORE_METRIC_VS_G1", scene="PVP", min_fp=14000, max_fp=18500))
    return rows


def ratios() -> list[dict]:
    # 23§6: observation 1.60 / 1.65, blocking 1.80 / 1.85, floor 1.20
    return [keyed("pve_dps_g3_g1", metric="PVE_DPS", numerator_band_id="G3", denominator_band_id="G1",
                  observation_fp=16000, blocking_fp=18000, floor_fp=12000),
            keyed("pvp_ehp_g3_g1", metric="PVP_EHP", numerator_band_id="G3", denominator_band_id="G1",
                  observation_fp=16500, blocking_fp=18500, floor_fp=12000)]


# ---------------------------------------------------------------- power formula and simulation (23§4, §10)
def power() -> list[dict]:
    def metric(mid, formula, window=None):
        m = {"metric_id": mid, "formula": {"formula": formula, "rounding": "ROUND_HALF_UP"}}
        if window:
            m["window_ms"] = window
        return m
    return [keyed("power_v1", metrics=[
        metric("DPS_60", "build.power.dps_60", 60000), metric("Burst_3", "build.power.burst_3", 3000),
        metric("EHP", "build.power.ehp"), metric("Recovery_5", "build.power.recovery_5", 5000),
        metric("Control_60", "build.power.control_60", 60000), metric("Mobility_60", "build.power.mobility_60", 60000)],
        scenes=["PVE", "PVP"],
        excluded_contributions=["OVERHEAL", "SHIELD_OVERWRITE", "CC_ON_IMMUNE", "EMPTY_DISPLACEMENT", "SUMMON_INVALID_HIT"],
        normalization_baseline="SAME_NODE_SAME_ROLE_G1", display_clamp={"min_fp": 5000, "max_fp": 18000},
        display_score_formula={"formula": "build.power.display_score", "rounding": "ROUND_HALF_UP"},
        role_weight_profile_ids=[r.lower() for r in ROLE_WEIGHTS], upgrade_compare={"other_core_metric_max_drop_bps": 200})]


def simulation() -> list[dict]:
    return [keyed("cycle_v1", virtual_character_count=1000000, class_population_share={"min_bps": 1500, "max_bps": 3500},
                  daily_active_hours_h=[1, 2, 4], group_modes=["SOLO", "FIXED_PARTY", "GUILD"],
                  trade_participation_bps=[0, 4000, 8000], auto_per_day_min=[0, 45, 90], auto_baseline_level="MID",
                  modeled_factors=["DEATH_FAILURE", "DISCONNECT", "SLOT_DUPLICATE", "BINDING_PROPAGATION", "MARKET_TAX"],
                  percentiles=[10, 50, 90, 99], source_breakdown=["SELF_DROP", "DISTRIBUTION", "TRADE", "CRAFT", "ACTIVITY"],
                  required_outputs=["ATTAIN_HOURS", "SOURCE_SHARE", "SLOT_COMPLETION", "CURRENCY_FLOW", "TOP_ASSET_CONCENTRATION",
                                    "CLASS_POPULATION_IMPACT", "NEWCOMER_CATCHUP", "TRADE_GAP"],
                  newcomer_server_age_d=[90, 180, 365])]


# ---------------------------------------------------------------- spawn groups (10§7)
AREAS = {  # area -> (id prefix of monster templates, region label)
    "qingqiu": "m1", "heishui": "m2", "chiyan_shan": "m3", "chiyan_deep": "m4", "kunlun": "m5",
}
KINDS = {  # suffix -> ranks of the monster pool
    "normal": ("NORMAL_MELEE", "NORMAL_RANGED", "NORMAL_HEAVY"), "elite": ("ELITE",), "rare": ("RARE",),
    "region_boss": ("REGION_BOSS",),
}
SPAWN_PARAMS = {  # window [lo, hi] ms and budget caps, 10§7 tables
    "respawn.normal": ("_ms", [8000, 12000]), "respawn.elite": ("_ms", [240000, 480000]),
    "respawn.rare": ("_ms", [480000, 900000]), "respawn.cave_boss": ("_ms", [900000, 1500000]),
    "respawn.region_boss": ("_ms", [2100000, 3600000]), "respawn.team_boss": ("_ms", [5400000, 9000000]),
    "respawn.cave_resource_room": ("_ms", [240000, 360000]), "respawn.cave_elite_room": ("_ms", [600000, 900000]),
    "cap.normal": ("_count", 1800), "cap.elite": ("_count", 15), "cap.rare": ("_count", 7),
    "cap.region_boss": ("_count", 2), "cap.cave_resource_room_runs": ("_count", 8),
    "cap.cave_elite_room_runs": ("_count", 4), "cap.cave_boss_room": ("_count", 2),
}


def spawn_groups(monsters: list[dict]) -> list[dict]:
    rows = []
    for area, prefix in AREAS.items():
        for kind, ranks in KINDS.items():
            pool = [m["id"] for m in monsters if m["id"].startswith(prefix) and m["rank"] in ranks]
            if not pool:
                continue
            pid = f"{area}_{kind}"
            rows.append({"id": pid, "display_name_key": loc("world", "spawn", pid), "pool_id": pid, "map_id": None,
                         "monster_pool": pool, "points": [], "alive_limit": None,
                         "respawn_window_ref": f"param:WORLD-SPAWN-GROUPS-V1/respawn.{kind}",
                         "budget_id": "SPAWN-" + kind.upper().replace("_", "-"),
                         "budget": {"cap_ref": f"param:WORLD-SPAWN-GROUPS-V1/cap.{kind}", "unit": "PER_HOUR_PER_LINE",
                                    "on_exhausted": "DEFER", "scale_with_population": False}})
    return rows


# ---------------------------------------------------------------- monthly pass (20§6, 00§3.3)
MONTHLY_PARAMS = {
    "duration": ("_d", 30), "stack_days": ("_d", 180),
    "multiplier": ("_fp", 11000), "listing_cap_bonus": ("_count", 5),
}


def monthly_pass() -> list[dict]:
    p = "param:COMMERCE-MONTHLY-PASS-V1/"
    return [{"id": "monthly_pass", "display_name_key": loc("commerce", "monthly_pass"),
             "duration_ref": p + "duration", "stack_days_ref": p + "stack_days",
             "cultivation_bonus": {"multiplier_fp_ref": p + "multiplier", "budget_id": "CULT-PASS", "applies_to": ["KILL", "QUEST"]},
             "offline_daily_cap_std_hours_ref": "param:REALM-CULTIVATION-SOURCES-V1/pass_daily_cap_std_hours",
             "listing_cap_bonus_ref": p + "listing_cap_bonus", "other_resource_delta": "ZERO", "refund_state": "REFUNDED"}]


def main() -> None:
    import yaml
    from common import ROOT
    with open(os.path.join(ROOT, "affix", "affixes.yaml"), encoding="utf-8") as f:
        legal: dict[str, list[str]] = {}
        for a in yaml.safe_load(f)["rows"]:
            for s in a["eligible_slots"]:
                legal.setdefault(s, []).append(a["id"])
    with open(os.path.join(ROOT, "monster", "monster_templates.yaml"), encoding="utf-8") as f:
        monsters = yaml.safe_load(f)["rows"]
    slots = ["weapon", "robe", "crown", "bracer", "boots", "necklace", "ring", "pendant"]
    src = ["02_requirements/23"]
    table(f"{BUILDS}/build_band", "build_band", [src[0] + "§3", "02_requirements/00§5"], bands(), CHANGE)
    table(f"{BUILDS}/role_weight_profile", "role_weight_profile", [src[0] + "§4.2"], roles(), CHANGE)
    table(f"{BUILDS}/build_recommendation", "build_recommendation", [src[0] + "§5", src[0] + "§6"], recommendations(), CHANGE,
          "alternate_skills 只录原文写明被替换技能的项；青冥·青元的青冥剑阵与百草·毒经的百毒归炉原文只写“须替换其中一槽”，不录。")
    table(f"{BUILDS}/qualified_affix_rule", "qualified_affix_rule", [src[0] + "§2", src[0] + "§3", "02_requirements/07§7"],
          qualified({s: legal[s] for s in slots}), CHANGE,
          "合格清单按“对五项指标有可测正贡献”推出（排除规则见 tools/datagen/d10b.py）；青冥·杀伐八槽的合格数与 23§3 的示例一致；其余七条功法经 band 判定反推核对（标尺词条全部合格、合格家族不低于合法家族 85%）后转为 active（DEC-2026-083、DEC-2026-093，ISS-111）；镇岳两条坦克功法不计治疗增幅（DEC-2026-095）。")
    table(f"{BUILDS}/graduation_target", "graduation_target", [src[0] + "§7.3", "02_requirements/00§5"], graduation(), CHANGE)
    table(f"{BUILDS}/source_contribution_target", "source_contribution_target", [src[0] + "§7.4"], sources(), CHANGE)
    table(f"{BUILDS}/band_attribute_range", "band_attribute_range", [src[0] + "§6"], ranges(), CHANGE)
    table(f"{BUILDS}/band_ratio_limit", "band_ratio_limit", [src[0] + "§6"], ratios(), CHANGE)
    table(f"{BUILDS}/power_formula_version", "power_formula_version", [src[0] + "§4.1", src[0] + "§4.2", src[0] + "§4.3"], power(),
          CHANGE, "公式 ID 暂取 build.power.*，公式库尚未导出；指标取整原文未写，暂记 ROUND_HALF_UP（展示评分以外）。")
    table(f"{BUILDS}/simulation_scenario", "simulation_scenario", [src[0] + "§10"], simulation(), CHANGE,
          "auto_per_day_min 三档取 0、一半、全额（AUTO-BATTLE-V1 的 account_daily_budget 为 90 分钟），原文只写“手动/自动比例”。")
    params("combat", "COMBAT-GRADUATION-TARGET-V1", ["02_requirements/00§5", "02_requirements/23§7.3"],
           GRAD_PARAMS, CHANGE, "分钟；G1 的 P50 按各大境界预计停留时间 4/12/24/50/50 小时的 25% 取 2–8 小时，即 2/3/6/8/8 小时。")
    params("world", "WORLD-SPAWN-GROUPS-V1", ["02_requirements/10§7"], SPAWN_PARAMS, CHANGE,
           "窗口写 [下限, 上限]；预算是每个普通带、每个精英点、稀有巡游、区域妖王的每小时上限，洞天项为每局轮数。")
    table("world/spawn_groups", "spawn_groups", ["02_requirements/10§7"], spawn_groups(monsters), CHANGE,
          "只录刷新窗口与预算：map_id、points、alive_limit 留到 P1、P2；洞天房组随 P4 洞天内容录入（ISS-108）。")
    params("commerce", "COMMERCE-MONTHLY-PASS-V1", ["02_requirements/20§6", "02_requirements/00§3.3"],
           MONTHLY_PARAMS, CHANGE)
    table("commerce/monthly_pass", "monthly_pass", ["02_requirements/20§6"], monthly_pass(), CHANGE,
          "只录修行加成与挂单上限；refund_state 取订单状态 REFUNDED（20§11），原文未写该字段的取值。")


if __name__ == "__main__":
    main()
