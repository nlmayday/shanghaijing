// 选角与创建界面用到的静态数据：门派顺序、名称长度范围。数值与 data/config 一致，由 roster-data.test.ts 对照检查。
import { hasCopy, lookupCopy } from "../../../i18n";

/** 门派 ID，顺序同 data/config/class/classes.yaml。是否可创建不在这里：由服务端的开放名单给出。 */
export const CLASS_IDS = ["qmj", "zyw", "bcd", "wly"] as const;
export type ClassId = (typeof CLASS_IDS)[number];

/** 名称长度范围，同 data/config/account/names.yaml。只用于即时提示，最终以服务端校验为准。 */
export const NAME_RULES = { minChars: 2, maxChars: 8 } as const;

/** 外观预设：本阶段没有外观配置（ISS-153），创建请求固定带这个默认值。 */
export const DEFAULT_APPEARANCE_PRESET = "default";

/** 门派说明只有定位与团队作用：攻击距离、操作复杂度的分级设计未给，先不显示（ISS-147，DEC-2026-118④）。 */
export interface ClassView {
  readonly id: string;
  readonly name: string;
  readonly role: string;
  readonly team: string;
}

export function classView(id: string): ClassView {
  return {
    id,
    name: lookupCopy(`loc.class.${id}.name`),
    role: lookupCopy(`loc.class.${id}.role`),
    team: lookupCopy(`loc.class.${id}.team`),
  };
}

export function realmNodeName(node: number): string {
  return lookupCopy(`loc.realm.node_${String(node).padStart(2, "0")}.name`);
}

/** 地图名；服务端没给地图（从未进入的角色目前是空串）或这张地图没有文案时返回 null，详情里整行不显示。 */
export function mapName(mapId: string): string | null {
  const key = `loc.world.map.${mapId}`;
  return mapId !== "" && hasCopy(key) ? lookupCopy(key) : null;
}

/** 按字符（码点）数长度，不是 UTF-16 单元数。 */
export function nameLength(name: string): number {
  return Array.from(name.normalize("NFKC")).length;
}

export type NameIssue = "length" | "symbol" | "latin-digit";

// 与服务端 account/names 同一顺序（15 §3.1）：长度 → 符号、标点、空白 → 拉丁字母、数字。
// 其他文字（如假名）不预判，交给服务端。
const SYMBOL_CHAR = /[\p{White_Space}\p{P}\p{S}]/u;
const LATIN_DIGIT_CHAR = /[\p{Script=Latin}\p{N}]/u;
const HAN_CHAR = /\p{Script=Han}/u;

/** 名称即时提示：只是辅助，不拦截提交，最终以服务端返回为准。 */
export function advisoryNameIssue(name: string): NameIssue | null {
  if (name.length === 0) return null;
  const n = nameLength(name);
  if (n < NAME_RULES.minChars || n > NAME_RULES.maxChars) return "length";
  const chars = Array.from(name.normalize("NFKC"));
  if (chars.some((c) => SYMBOL_CHAR.test(c))) return "symbol";
  return chars.some((c) => !HAN_CHAR.test(c) && LATIN_DIGIT_CHAR.test(c)) ? "latin-digit" : null;
}
