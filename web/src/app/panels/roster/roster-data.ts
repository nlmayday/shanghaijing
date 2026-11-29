// 选角与创建界面用到的静态数据：门派顺序、名称长度范围。数值与 data/config 一致，由 roster-data.test.ts 对照检查。
import { hasCopy, lookupCopy, t } from "../../../i18n";

/** 门派 ID，顺序同 data/config/class/classes.yaml。是否可创建不在这里：由服务端的开放名单给出。 */
export const CLASS_IDS = ["qmj", "zyw", "bcd", "wly"] as const;
export type ClassId = (typeof CLASS_IDS)[number];

/** 名称长度范围，同 data/config/account/names.yaml。只用于即时提示，最终以服务端校验为准。 */
export const NAME_RULES = { minChars: 2, maxChars: 8 } as const;

/** 外观预设：本阶段没有外观配置（ISS-153），创建请求固定带这个默认值。 */
export const DEFAULT_APPEARANCE_PRESET = "default";

export interface ClassView {
  readonly id: string;
  readonly name: string;
  readonly role: string;
  readonly range: string;
  readonly complexity: string;
  readonly team: string;
}

export function classView(id: string): ClassView {
  return {
    id,
    name: lookupCopy(`loc.class.${id}.name`),
    role: lookupCopy(`loc.class.${id}.role`),
    range: lookupCopy(`loc.class.${id}.range`),
    complexity: lookupCopy(`loc.class.${id}.complexity`),
    team: lookupCopy(`loc.class.${id}.team`),
  };
}

export function realmNodeName(node: number): string {
  return lookupCopy(`loc.realm.node_${String(node).padStart(2, "0")}.name`);
}

export function mapName(mapId: string): string {
  const key = `loc.world.map.${mapId}`;
  return hasCopy(key) ? lookupCopy(key) : t("loc.ui.role.map_unknown");
}

/** 按字符（码点）数长度，不是 UTF-16 单元数。 */
export function nameLength(name: string): number {
  return Array.from(name.normalize("NFKC")).length;
}

export function advisoryNameIssue(name: string): "length" | null {
  if (name.length === 0) return null;
  const n = nameLength(name);
  return n < NAME_RULES.minChars || n > NAME_RULES.maxChars ? "length" : null;
}
