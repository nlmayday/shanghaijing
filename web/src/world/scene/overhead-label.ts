// 头顶名字的取值（纯函数）：怪物显示名字而不是模板 ID。
// 文案表（HUD 文案包）随 HUD 分包懒加载，世界代码不静态引用它，由 WorldPage 在加载后用 setNameCopy 接入；接入前回退显示模板 ID。
// 顺序：下发的名字本身是文案键 → 按模板 ID 查 loc.monster.<模板ID>.name → 按下发名字当模板 ID 查 → 回退模板 ID 或下发名字。
import { npcName } from "../../i18n/npc";

export interface NameSource {
  readonly name: string;
  readonly templateId: string;
  readonly kind: "player" | "monster" | "dummy" | "npc";
  /** NPC 的 npc_id（EntityAppearance.npc_id）；名字按它查 NPC 文案表（P2-C14）。 */
  readonly npcId?: string;
  /** 异种词缀名称文案键（P2-C24）；有文案时名字前加“词缀名·”。 */
  readonly affixNameKey?: string;
}

export interface CopyLookup {
  has(key: string): boolean;
  lookup(key: string): string;
}

const KEY_PREFIX = "loc.";
const monsterNameKey = (id: string): string => `loc.monster.${id}.name`;

let installed: CopyLookup | null = null;
const NO_COPY: CopyLookup = { has: () => false, lookup: (k) => k };

/** 接入名字文案表；传 null 取消（测试用）。 */
export function setNameCopy(copy: CopyLookup | null): void {
  installed = copy;
}

export function resolveEntityName(source: NameSource, copy: CopyLookup = installed ?? NO_COPY): string {
  const base = baseName(source, copy);
  const affix = source.affixNameKey ?? "";
  return affix !== "" && copy.has(affix) ? `${copy.lookup(affix)}·${base}` : base;
}

function baseName(source: NameSource, copy: CopyLookup): string {
  if (source.kind === "player") return source.name;
  if (source.kind === "npc") return npcName(source.npcId ?? "");
  if (source.kind === "dummy" && copy.has(monsterNameKey("dummy"))) return copy.lookup(monsterNameKey("dummy"));
  if (source.name.startsWith(KEY_PREFIX) && copy.has(source.name)) return copy.lookup(source.name);
  for (const id of [source.templateId, source.name]) {
    if (id !== "" && copy.has(monsterNameKey(id))) return copy.lookup(monsterNameKey(id));
  }
  return source.templateId || source.name;
}
