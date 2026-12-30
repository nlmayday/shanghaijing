// GM 测试页（P2-D09）的表单拼装：把输入框文本拼成 GmDebugService 的 protojson 请求体（proto/shj/v1/gm.proto）。
// 只做形状校验，规则（品阶、模板、测试账号）由服务端判定；页面不算任何玩法数值。64 位整数按字符串发。
import type { JsonObject, JsonValue } from "@bufbuild/protobuf";
import { toUnit, UnitError } from "../api/units";

/** 输入不成形：field 是出错的字段键，页面按它取文案。 */
export class FormError extends Error {
  constructor(readonly field: string) {
    super(field);
  }
}

const UINT = /^\d+$/;

function positive(text: string, field: string): string {
  const t = text.trim();
  if (!UINT.test(t) || BigInt(t) <= 0n) throw new FormError(field);
  return BigInt(t).toString();
}

function uint32(text: string, field: string): number {
  const t = text.trim();
  if (!UINT.test(t)) throw new FormError(field);
  return Number(t);
}

function required(text: string, field: string): string {
  const t = text.trim();
  if (!t) throw new FormError(field);
  return t;
}

function lines(text: string): string[][] {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter(Boolean)
    .map((l) => l.split(/\s+/));
}

/** 堆叠：每行“模板 数量 [格位] [bound]”。 */
export function parseStacks(text: string): JsonObject[] {
  return lines(text).map((parts) => {
    const [templateId = "", amount = "", ...rest] = parts;
    const bound = rest[rest.length - 1] === "bound";
    const slots = bound ? rest.slice(0, -1) : rest;
    if (slots.length > 1) throw new FormError("stacks");
    const out: JsonObject = { templateId, amount: positive(amount, "stacks") };
    if (slots[0] !== undefined) out.slot = uint32(slots[0], "stacks");
    out.bound = bound;
    return out;
  });
}

/** 货币：每行“币种 数量”（只有入账，没有设余额）。 */
export function parseCurrencies(text: string): JsonObject[] {
  return lines(text).map((parts) => {
    if (parts.length !== 2) throw new FormError("currencies");
    const [currencyId = "", amount = ""] = parts;
    return { currencyId, amount: positive(amount, "currencies") };
  });
}

/** 词条：逗号分隔的“词条:档位”。 */
export function parseAffixes(text: string): JsonObject[] {
  return text
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean)
    .map((s) => {
      const [affixId = "", tier = "", extra] = s.split(":");
      if (!affixId || extra !== undefined) throw new FormError("affixes");
      return { affixId, tier: uint32(tier, "affixes") };
    });
}

export interface EquipInput {
  readonly templateId: string;
  readonly qualityId: string;
  readonly itemLevel: string;
  /** 资质倍率的十进制文本（1.2 = 1.20 倍），发成百万分比。 */
  readonly aptitude: string;
  readonly affixes: string;
  readonly slot: string;
  readonly bound: boolean;
}

function buildEquipment(e: EquipInput): JsonObject | undefined {
  const templateId = e.templateId.trim();
  if (!templateId) return undefined;
  const out: JsonObject = { templateId, qualityId: required(e.qualityId, "qualityId") };
  if (e.itemLevel.trim()) out.itemLevel = uint32(e.itemLevel, "itemLevel");
  if (e.aptitude.trim()) {
    try {
      out.aptitudeMicro = toUnit(e.aptitude, "micro");
    } catch (err) {
      if (err instanceof UnitError) throw new FormError("aptitude");
      throw err;
    }
  }
  const affixes = parseAffixes(e.affixes);
  if (affixes.length > 0) out.affixes = affixes;
  if (e.slot.trim()) out.slot = uint32(e.slot, "slot");
  out.bound = e.bound;
  return out;
}

export interface GrantInput {
  readonly characterId: string;
  readonly stacks: string;
  readonly equipment: EquipInput;
  readonly currencies: string;
  readonly cultivation: string;
}

/** GrantTestItems：堆叠、一件装备、货币、修为，至少一项。 */
export function buildGrant(g: GrantInput, requestId: string): JsonObject {
  const out: JsonObject = { characterId: required(g.characterId, "characterId"), requestId };
  const stacks = parseStacks(g.stacks);
  const equip = buildEquipment(g.equipment);
  const currencies = parseCurrencies(g.currencies);
  if (stacks.length > 0) out.stacks = stacks;
  if (equip) out.equipment = [equip];
  if (currencies.length > 0) out.currencies = currencies;
  if (g.cultivation.trim()) out.cultivation = positive(g.cultivation, "cultivation");
  if (Object.keys(out).length === 2) throw new FormError("grantEmpty");
  return out;
}

/** SetTestRealmNode。 */
export function buildRealmNode(characterId: string, node: string, requestId: string): JsonObject {
  return { characterId: required(characterId, "characterId"), requestId, node: uint32(node, "node") };
}

/** SetTestQuestState。 */
export function buildQuest(characterId: string, questId: string, state: string, requestId: string): JsonObject {
  return { characterId: required(characterId, "characterId"), requestId, questId: required(questId, "questId"), state: required(state, "state") };
}

export interface SampleInput {
  readonly monsterId: string;
  readonly seedFrom: string;
  readonly count: string;
  readonly node: string;
}

/** SampleLoot：不需要角色；节点不填由服务端取该怪物的刷新池节点。 */
export function buildSample(s: SampleInput): JsonObject {
  const out: JsonObject = { monsterId: required(s.monsterId, "monsterId") };
  const seed = s.seedFrom.trim();
  if (!UINT.test(seed)) throw new FormError("seedFrom");
  out.seedFrom = BigInt(seed).toString();
  out.count = Number(positive(s.count, "count"));
  if (s.node.trim()) out.node = uint32(s.node, "node");
  return out;
}

/** RenameTestCharacters（普通 JSON 路由，snake_case）：不给哈希为演练，给哈希为执行。 */
export function buildRename(planHash: string | undefined): JsonObject {
  return planHash === undefined ? { execute: false } : { execute: true, plan_hash: planHash };
}

export interface CellRow {
  readonly key: string;
  readonly count: number;
  /** 次数占死亡数的百分比文本；没有死亡数时为空。 */
  readonly share: string;
}

export interface CellGroup {
  readonly dimension: string;
  readonly rows: readonly CellRow[];
}

function isObject(v: JsonValue | undefined): v is JsonObject {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

/** 抽样回复的格按维度分组，组内按次数降序。 */
export function groupCells(resp: JsonObject): CellGroup[] {
  const deaths = Number(resp.deaths ?? 0);
  const cells = Array.isArray(resp.cells) ? resp.cells.filter(isObject) : [];
  const byDim = new Map<string, CellRow[]>();
  for (const c of cells) {
    const dimension = String(c.dimension ?? "");
    const count = Number(c.count ?? 0);
    const share = deaths > 0 ? `${((count * 100) / deaths).toFixed(2)}%` : "";
    byDim.set(dimension, [...(byDim.get(dimension) ?? []), { key: String(c.key ?? ""), count, share }]);
  }
  return [...byDim.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([dimension, rows]) => ({ dimension, rows: [...rows].sort((a, b) => b.count - a.count) }));
}

/** 资产命令 HTTP 200 但结果不是 SUCCESS 时的原因码与结果名。 */
export function commandFailure(json: JsonObject): { code: string; detail: string } | undefined {
  const r = json.result;
  if (!isObject(r) || typeof r.result !== "string" || r.result === "ASSET_RESULT_SUCCESS") return undefined;
  return { code: typeof r.errorCode === "string" ? r.errorCode : "", detail: r.result };
}

/** InspectCharacter（只读，不检查测试账号；回复带 testAccount）。 */
export function buildInspect(characterId: string): JsonObject {
  return { characterId: required(characterId, "characterId") };
}

/** InspectCharacter 按角色名查（与 characterId 二选一；查不到回 CHARACTER_NOT_FOUND）。 */
export function buildInspectByName(name: string): JsonObject {
  return { name: required(name, "name") };
}

export interface BagEquipment {
  readonly itemId: string;
  readonly label: string;
  /** GM 与测试产生的实例（items.test_marked）。 */
  readonly testMarked: boolean;
}

/** 只读查询回复里位置为背包的装备实例（ItemInstanceView.location = ITEM_LOCATION_BAG）。 */
export function bagEquipment(inspect: JsonObject): BagEquipment[] {
  const assets = isObject(inspect.assets) ? inspect.assets : {};
  const items = Array.isArray(assets.items) ? assets.items.filter(isObject) : [];
  return items
    .filter((i) => i.location === "ITEM_LOCATION_BAG")
    .map((i) => ({
      itemId: String(i.instanceId ?? ""),
      label: [i.templateId, i.qualityId, i.itemLevel].filter((v) => v !== undefined && v !== "").map(String).join(" · "),
      testMarked: i.testMarked === true,
    }));
}

/** EquipTestItem：装备位不填时服务端按正式穿戴规则选位。 */
export function buildEquip(characterId: string, itemId: string, equipSlot: string, requestId: string): JsonObject {
  const out: JsonObject = { characterId: required(characterId, "characterId"), requestId, itemId: required(itemId, "itemId") };
  if (equipSlot.trim()) out.equipSlot = equipSlot.trim();
  return out;
}

export interface PanelRow {
  readonly statId: string;
  readonly before: string;
  readonly after: string;
  /** 后减前（带符号）；只在一边出现时为空。 */
  readonly delta: string;
}

function statMap(v: JsonValue | undefined): Map<string, string> {
  const rows = Array.isArray(v) ? v.filter(isObject) : [];
  return new Map(rows.map((r) => [String(r.statId ?? ""), String(r.value ?? "0")]));
}

/** 面板前后按属性 ID 对齐：先按穿后的顺序，再补只在穿前出现的属性。显示用的差值，不是玩法计算。 */
export function panelDiff(before: JsonValue | undefined, after: JsonValue | undefined): PanelRow[] {
  const b = statMap(before);
  const a = statMap(after);
  const ids = [...a.keys(), ...[...b.keys()].filter((k) => !a.has(k))];
  return ids.map((statId) => {
    const bv = b.get(statId) ?? "";
    const av = a.get(statId) ?? "";
    let delta = "";
    if (bv && av) {
      const d = BigInt(av) - BigInt(bv);
      delta = d > 0n ? `+${d}` : d.toString();
    }
    return { statId, before: bv, after: av, delta };
  });
}
