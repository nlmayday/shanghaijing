// 工作台页面清单（P0-D16）：每页对应 CalcService 的一个方法与一份表单规格。
// 表单只收输入，不带任何玩法默认值；可选项尽量来自 GetCatalog。
import type { DescMessage } from "@bufbuild/protobuf";
import type { FieldSpec, FormSpec } from "../api/forms";
import {
  CalcAttributePanelRequestSchema,
  CalcAttributePanelResponseSchema,
  CalcControlDurationRequestSchema,
  CalcControlDurationResponseSchema,
  CalcDamageRequestSchema,
  CalcDamageResponseSchema,
  CalcHealShieldRequestSchema,
  CalcHealShieldResponseSchema,
  CalcSkillCostRequestSchema,
  CalcSkillCostResponseSchema,
} from "../gen/shj/v1/gm_calc_combat_pb";
import {
  CalcProductionCostRequestSchema,
  CalcProductionCostResponseSchema,
  CalcSoulRequestSchema,
  CalcSoulResponseSchema,
  GenerateEquipmentRequestSchema,
  GenerateEquipmentResponseSchema,
  SimulateLootRequestSchema,
  SimulateLootResponseSchema,
} from "../gen/shj/v1/gm_calc_item_pb";
import {
  ListReviewItemsRequestSchema,
  ListReviewItemsResponseSchema,
  RecomputeWithOverridesRequestSchema,
  RecomputeWithOverridesResponseSchema,
} from "../gen/shj/v1/gm_calc_pb";
import {
  CalcGrowthTimeRequestSchema,
  CalcGrowthTimeResponseSchema,
  CalcGraduationCycleRequestSchema,
  CalcGraduationCycleResponseSchema,
  CalcMatchDurationRequestSchema,
  CalcMatchDurationResponseSchema,
  CalcRewardLedgerRequestSchema,
  CalcRewardLedgerResponseSchema,
  CalcRiskRequestSchema,
  CalcRiskResponseSchema,
  QueryCombatMatrixRequestSchema,
  QueryCombatMatrixResponseSchema,
} from "../gen/shj/v1/gm_calc_sim_pb";
import { GetConfigStatusRequestSchema, GetConfigStatusResponseSchema } from "../gen/shj/v1/gm_calc_types_pb";

export interface PageSpec extends FormSpec {
  readonly id: string;
  readonly method: string;
  readonly response: DescMessage;
  /** 选项取自 GetCatalog 的字段：字段路径 → 目录类别。 */
  readonly catalog?: Readonly<Record<string, string>>;
  /** 页面标注：文案表里的键，显示在页头下方。 */
  readonly noteKey?: "ledgerQuestTemporary";
}

const SCENES = ["PVE", "PVP", "VEIN_WAR", "DUEL", "CAVE"] as const;
const BANDS = ["BUILD_BAND_G0", "BUILD_BAND_G1", "BUILD_BAND_G2", "BUILD_BAND_G3"] as const;

const f = (path: string, kind: FieldSpec["kind"], options?: readonly string[]): FieldSpec => (options ? { path, kind, options } : { path, kind });

const damageFields: readonly FieldSpec[] = [
  f("sceneType", "enum", SCENES),
  f("attacker.attackMin", "int"),
  f("attacker.attackMax", "int"),
  f("attacker.attackSampleUMicro", "micro"),
  f("attacker.critChanceBps", "percent"),
  f("attacker.critMultBps", "percent"),
  f("attacker.damageBonusBps", "percent"),
  f("attacker.percentPenBps", "percent"),
  f("attacker.flatPen", "int"),
  f("target.defense", "int"),
  f("target.k", "int"),
  f("target.node", "int"),
  f("target.critResistBps", "percent"),
  f("target.critDamageReduceBps", "percent"),
  f("target.vulnerabilityBps", "percent"),
  f("target.damageReductionBps", "percent"),
  f("target.percentArmorBreakBps", "percent"),
  f("target.flatArmorBreak", "int"),
  f("target.blockChanceBps", "percent"),
  f("target.blockReductionBps", "percent"),
  f("skill.coefficientFp", "ratio"),
  f("skill.flatDamage", "int"),
  f("skill.critDisabled", "bool"),
  f("skill.blockable", "bool"),
];

const healFields: readonly FieldSpec[] = [
  f("sceneType", "enum", SCENES),
  f("avgAttack", "int"),
  f("targetMaxHp", "int"),
  f("selfCast", "bool"),
  f("heal.coefficientFp", "ratio"),
  f("heal.flatHeal", "int"),
  f("heal.healBonusBps", "percent"),
  f("heal.healReceivedBps", "percent"),
  f("heal.antiHealBps", "percent"),
  f("heal.targetMissingHp", "int"),
  f("heal.aoeSourceRank", "int"),
  f("heal.budgetRemaining", "int"),
  f("shield.coefficientFp", "ratio"),
  f("shield.flatShield", "int"),
  f("shield.maxHpRatioBps", "percent"),
  f("shield.shieldBonusBps", "percent"),
  f("shield.existingShieldTotal", "int"),
  f("lifesteal.actualHpLoss", "int"),
  f("lifesteal.lifestealBps", "percent"),
  f("lifesteal.targetIndex", "int"),
  f("recoveryEvents", "recoveryEvents"),
];

const panelBase: readonly FieldSpec[] = [f("node", "int"), f("classId", "enum"), f("manualId", "enum")];
const panelCatalog = { classId: "class", manualId: "manual" };

export const PAGES: readonly PageSpec[] = [
  { id: "home", method: "GetConfigStatus", request: GetConfigStatusRequestSchema, response: GetConfigStatusResponseSchema, fields: [] },
  { id: "damage", method: "CalcDamage", request: CalcDamageRequestSchema, response: CalcDamageResponseSchema, fields: damageFields, catalog: { sceneType: "scene_type" } },
  {
    id: "caps", method: "CalcAttributePanel", request: CalcAttributePanelRequestSchema, response: CalcAttributePanelResponseSchema,
    fields: [...panelBase, f("targetCritResistBps", "percent"), f("extraSources", "attrSources")], catalog: panelCatalog,
  },
  { id: "heal", method: "CalcHealShield", request: CalcHealShieldRequestSchema, response: CalcHealShieldResponseSchema, fields: healFields, catalog: { sceneType: "scene_type" } },
  {
    id: "control", method: "CalcControlDuration", request: CalcControlDurationRequestSchema, response: CalcControlDurationResponseSchema,
    fields: [f("drGroup", "enum"), f("baseDurationMs", "seconds"), f("tenacityBps", "percent"), f("superArmor", "bool"), f("applyOffsetsMs", "secondsList")],
    catalog: { drGroup: "dr_group" },
  },
  {
    id: "realm", method: "CalcAttributePanel", request: CalcAttributePanelRequestSchema, response: CalcAttributePanelResponseSchema,
    fields: [...panelBase, f("includeStandardEquipment", "bool")], catalog: panelCatalog,
  },
  {
    id: "skill", method: "CalcSkillCost", request: CalcSkillCostRequestSchema, response: CalcSkillCostResponseSchema,
    fields: [f("skillIds", "textList"), f("node", "int"), f("includeManualOutput", "bool"), f("referenceManualId", "enum")],
    catalog: { referenceManualId: "manual" },
  },
  {
    id: "equipment", method: "GenerateEquipment", request: GenerateEquipmentRequestSchema, response: GenerateEquipmentResponseSchema,
    fields: [
      f("node", "int"), f("slotId", "enum"), f("qualityId", "enum"), f("classId", "enum"), f("templateId", "enum"), f("itemLevel", "int"),
      f("aptitudeMicro", "micro"), f("setId", "enum"), f("uniqueId", "enum"), f("forcedAffixes", "affixList"),
    ],
    catalog: { slotId: "slot", qualityId: "quality", classId: "class", templateId: "template", setId: "set", uniqueId: "unique" },
  },
  {
    id: "production", method: "CalcProductionCost", request: CalcProductionCostRequestSchema, response: CalcProductionCostResponseSchema,
    fields: [
      f("op", "enum", ["PRODUCTION_OP_ENHANCE", "PRODUCTION_OP_CRAFT", "PRODUCTION_OP_REFORGE", "PRODUCTION_OP_SALVAGE", "PRODUCTION_OP_INHERIT"]),
      f("node", "int"), f("slotIds", "textList"), f("fromLevel", "int"), f("toLevel", "int"), f("qualityId", "enum"),
      f("inherit.sourceNode", "int"), f("inherit.sourceSlotId", "enum"), f("inherit.sourceEnhanceLevel", "int"),
      f("inherit.targetNode", "int"), f("inherit.targetSlotId", "enum"), f("inherit.targetEnhanceLevel", "int"),
    ],
    catalog: { qualityId: "quality", "inherit.sourceSlotId": "slot", "inherit.targetSlotId": "slot" },
  },
  {
    id: "soul", method: "CalcSoul", request: CalcSoulRequestSchema, response: CalcSoulResponseSchema,
    fields: [f("speciesId", "enum"), f("qualityId", "enum"), f("aptitudeMicro", "micro"), f("passiveId", "text"), f("wearerNode", "int"), f("synthesis", "soulParents")],
    catalog: { speciesId: "species", qualityId: "quality" },
  },
  {
    id: "loot", method: "SimulateLoot", request: SimulateLootRequestSchema, response: SimulateLootResponseSchema,
    fields: [f("monsterRank", "enum"), f("qualityPoolId", "enum"), f("node", "int"), f("samples", "int"), f("luck", "int"), f("autoBattle", "bool"), f("checkGenerationLegality", "bool")],
    catalog: { monsterRank: "monster_rank", qualityPoolId: "quality_pool" },
  },
  {
    id: "risk", method: "CalcRisk", request: CalcRiskRequestSchema, response: CalcRiskResponseSchema,
    fields: [
      f("sinValue", "int"), f("node", "int"), f("spiritStoneBalance", "int"),
      f("sinEvent.illegalAttack", "bool"), f("sinEvent.illegalKill", "bool"), f("sinEvent.realmGap", "int"), f("sinEvent.mutualFight", "bool"),
    ],
  },
  {
    id: "match", method: "CalcMatchDuration", request: CalcMatchDurationRequestSchema, response: CalcMatchDurationResponseSchema,
    fields: [
      f("band", "enum", BANDS),
      f("bandEnd", "enum", ["ATTRIBUTE_BAND_END_ATTACK", "ATTRIBUTE_BAND_END_MIDDLE", "ATTRIBUTE_BAND_END_DEFENSE"]),
      f("attackerManualId", "enum"), f("defenderManualId", "enum"),
      f("opening", "enum", ["OPENING_DISTANCE_MELEE", "OPENING_DISTANCE_RANGED"]), f("simulations", "int"),
    ],
    catalog: { attackerManualId: "manual", defenderManualId: "manual" },
  },
  {
    id: "matrix", method: "QueryCombatMatrix", request: QueryCombatMatrixRequestSchema, response: QueryCombatMatrixResponseSchema,
    fields: [f("runId", "text"), f("manualIds", "textList"), f("bands", "textList"), f("modes", "textList"), f("targetModes", "textList"), f("flaggedOnly", "bool")],
  },
  {
    id: "growth", method: "CalcGrowthTime", request: CalcGrowthTimeRequestSchema, response: CalcGrowthTimeResponseSchema,
    fields: [
      f("dailyEffectiveMs", "hours"), f("manualShareBps", "percent"), f("offlineMeditation", "bool"), f("monthlyPass", "bool"),
      f("serverMedianNode", "int"), f("targetNode", "int"), f("virtualCharacters", "int"),
    ],
  },
  {
    id: "graduation", method: "CalcGraduationCycle", request: CalcGraduationCycleRequestSchema, response: CalcGraduationCycleResponseSchema,
    fields: [
      f("bands", "textList"), f("virtualCharacters", "int"), f("dailyEffectiveMs", "hours"), f("tradeParticipationBps", "percent"),
      f("partyMode", "enum", ["PARTY_MODE_SOLO", "PARTY_MODE_FIXED_PARTY", "PARTY_MODE_SECT"]), f("manualShareBps", "percent"),
    ],
  },
  {
    id: "ledger", method: "CalcRewardLedger", request: CalcRewardLedgerRequestSchema, response: CalcRewardLedgerResponseSchema,
    fields: [f("realmId", "enum")], catalog: { realmId: "realm" }, noteKey: "ledgerQuestTemporary",
  },
  {
    // 参数覆盖前后差异（BG-10）：覆盖项取自页顶覆盖面板，基线与覆盖用同一种子（P0-D14）。
    id: "impact", method: "RecomputeWithOverrides", request: RecomputeWithOverridesRequestSchema, response: RecomputeWithOverridesResponseSchema,
    fields: [f("reports", "textList", ["IMPACT_REPORT_GRADUATION", "IMPACT_REPORT_ECONOMY"])],
  },
  { id: "review", method: "ListReviewItems", request: ListReviewItemsRequestSchema, response: ListReviewItemsResponseSchema, fields: [] },
];

export function pageById(id: string): PageSpec {
  return PAGES.find((p) => p.id === id) ?? (PAGES[0] as PageSpec);
}
