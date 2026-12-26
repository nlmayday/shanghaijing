// 属性明细并进角色面板行（UI-CHAR-002）：上限、溢出、来源一律取服务端 AttributeDetailView，客户端只换显示格式、
// 不汇总、不判断上限（02_requirements/05 §10.5）。有效值仍取 AttributesSync（两者同一次重算下发）。
import { AttributeSourceGroup, type AttributeDetail, type AttributeDetailView, type AttributeSource } from "../../../gen/shj/v1/world_combat_pb";
import type { AttrId, AttrRow, AttrSource, AttrSourceGroup, AttrSourceRule } from "./character-model";

/** 面板行 → 服务端属性 ID；攻击是区间，下端 ATK_MIN、上端 ATK_MAX。 */
const STAT_OF: Readonly<Record<AttrId, string>> = {
  hp_max: "HP_MAX",
  mp_max: "MP_MAX",
  attack: "ATK_MIN",
  defense: "DEF",
  crit_rate: "CRIT_CHANCE",
  crit_damage: "CRIT_MULT",
};
const ATTACK_MAX = "ATK_MAX";

const GROUPS: ReadonlyMap<AttributeSourceGroup, AttrSourceGroup> = new Map([
  [AttributeSourceGroup.BASE, "base"],
  [AttributeSourceGroup.EQUIPMENT, "equipment"],
  [AttributeSourceGroup.MANUAL, "manual"],
  [AttributeSourceGroup.BEAST_SOUL, "soul"],
  [AttributeSourceGroup.REALM, "realm"],
  [AttributeSourceGroup.SET, "set"],
  [AttributeSourceGroup.TEMPORARY, "temporary"],
]);

/** 来源名：装备按实例 ID 找物品名；其余分组暂无名字表，只写分组名。 */
export type SourceNamer = (sourceId: string) => string | null;

const keyOf = (s: AttributeSource): string => `${s.group}:${s.sourceId}`;

const RULES: ReadonlyMap<string, AttrSourceRule> = new Map([
  ["rule:attack_spread", "attack_spread"],
  ["rule:stat_cap", "stat_cap"],
  ["rule:stat_floor", "stat_floor"],
  ["gm", "gm"],
]);

const ruleOf = (group: AttrSourceGroup, sourceId: string): { readonly rule?: AttrSourceRule } => {
  const rule = group === "other" ? RULES.get(sourceId) : undefined;
  return rule === undefined ? {} : { rule };
};

function sourceOf(s: AttributeSource, nameOf: SourceNamer, upper: AttributeSource | undefined): AttrSource {
  const group = GROUPS.get(s.group) ?? "other";
  return {
    group,
    name: group === "equipment" ? nameOf(s.sourceId) : null,
    effective: Number(s.effectiveValue),
    ...(upper === undefined ? {} : { max: Number(upper.effectiveValue) }),
    overflow: Number(s.overflow),
    capVersion: s.capVersion,
    ...ruleOf(group, s.sourceId),
  };
}

/** 攻击区间：只在上端出现的来源（如只有上端被截断的 rule:stat_cap）补成下端 0 的一行，免得丢掉。 */
function upperOnly(d: AttributeDetail, upper: AttributeDetail | undefined, nameOf: SourceNamer): AttrSource[] {
  if (upper === undefined) return [];
  const lowers = new Set(d.sources.map(keyOf));
  return upper.sources.filter((s) => !lowers.has(keyOf(s))).map((s) => ({ ...sourceOf(s, nameOf, s), effective: 0 }));
}

function merge(row: AttrRow, d: AttributeDetail, upper: AttributeDetail | undefined, nameOf: SourceNamer): AttrRow {
  const uppers = new Map((upper?.sources ?? []).map((s) => [keyOf(s), s]));
  return {
    ...row,
    cap: d.permanentCap === undefined ? null : Number(d.permanentCap),
    combatCap: d.combatCap === undefined ? null : Number(d.combatCap),
    overflow: Number(d.overflow),
    sources: [...d.sources.map((s) => sourceOf(s, nameOf, uppers.get(keyOf(s)))), ...upperOnly(d, upper, nameOf)],
  };
}

/** 有明细就把上限、溢出与来源并进对应行；没有明细原样返回。 */
export function withAttrDetail(rows: readonly AttrRow[], view: AttributeDetailView | null, nameOf: SourceNamer): readonly AttrRow[] {
  if (view === null) return rows;
  const byStat = new Map(view.attributes.map((a) => [a.statId, a]));
  return rows.map((row) => {
    const d = byStat.get(STAT_OF[row.id]);
    if (d === undefined) return row;
    return merge(row, d, row.id === "attack" ? byStat.get(ATTACK_MAX) : undefined, nameOf);
  });
}
