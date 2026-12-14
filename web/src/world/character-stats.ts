// 角色面板的属性行：取 AttributesSync 推下来的有效值（服务端原值，B07 穿脱后同 tick 推送），只换成面板的行。
// 上限与溢出要等属性来源明细（AttributeDetailRequest，后续任务），这里一律按无上限显示。
import type { AttrRow } from "../app/panels/character/character-model";
import type { CharacterIdentity } from "../app/panels/character/character-assets";

type Plain = { readonly id: AttrRow["id"]; readonly stat: string; readonly unit: AttrRow["unit"] };

/** 面板顺序；攻击单独处理（ATK_MIN–ATK_MAX 区间）。键名同服务端 rules/attr 的 StatID。 */
const BEFORE_ATTACK: readonly Plain[] = [
  { id: "hp_max", stat: "HP_MAX", unit: "flat" },
  { id: "mp_max", stat: "MP_MAX", unit: "flat" },
];
const AFTER_ATTACK: readonly Plain[] = [
  { id: "defense", stat: "DEF", unit: "flat" },
  { id: "crit_rate", stat: "CRIT_CHANCE", unit: "bps" },
  { id: "crit_damage", stat: "CRIT_MULT", unit: "bps" },
];

const plainRow = (stats: ReadonlyMap<string, number>, p: Plain): AttrRow | null => {
  const v = stats.get(p.stat);
  return v === undefined ? null : { id: p.id, effective: v, cap: null, overflow: 0, unit: p.unit };
};

function attackRow(stats: ReadonlyMap<string, number>): AttrRow | null {
  const min = stats.get("ATK_MIN");
  const max = stats.get("ATK_MAX");
  if (min === undefined) return null;
  return { id: "attack", effective: min, ...(max === undefined ? {} : { max }), cap: null, overflow: 0, unit: "flat" };
}

export function attrRowsOf(stats: ReadonlyMap<string, number>): readonly AttrRow[] {
  const rows = [...BEFORE_ATTACK.map((p) => plainRow(stats, p)), attackRow(stats), ...AFTER_ATTACK.map((p) => plainRow(stats, p))];
  return rows.filter((r): r is AttrRow => r !== null);
}

/** 身份读取需要的自己状态（SelfStatus 的子集）。 */
export interface IdentitySource {
  readonly name: string;
  readonly classId: string;
  readonly realmNode: number;
  readonly panelVersion: number;
  readonly stats: ReadonlyMap<string, number>;
}

const EMPTY: CharacterIdentity = { name: "", classId: "", realmNode: 0, attrs: [] };

/** 带缓存的身份读取：键不变返回同一对象，供 useSyncExternalStore 直接用（世界每 tick 通知不会引起重绘）。 */
export function identityReader(readSelf: () => IdentitySource | null): () => CharacterIdentity {
  let key = "";
  let last = EMPTY;
  return () => {
    const self = readSelf();
    if (self === null) return EMPTY;
    const next = `${self.name}|${self.classId}|${self.realmNode}|${self.panelVersion}`;
    if (next !== key) {
      key = next;
      last = { name: self.name, classId: self.classId, realmNode: self.realmNode, attrs: attrRowsOf(self.stats) };
    }
    return last;
  };
}
