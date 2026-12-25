// 头顶名字的取值（纯函数）：怪物显示名字而不是模板 ID。
// 文案表（HUD 文案包）随 HUD 分包懒加载，世界代码不静态引用它，由 WorldPage 在加载后用 setNameCopy 接入；接入前回退显示模板 ID。
// 顺序：下发的名字本身是文案键 → 按模板 ID 查 loc.monster.<模板ID>.name → 按下发名字当模板 ID 查 → 回退模板 ID 或下发名字。
import { MonsterRank } from "../../gen/shj/v1/world_pb";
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
  const { affix, base } = entityNameParts(source, copy);
  return affix + base;
}

/** 头顶名字分两段：词缀前缀（含分隔点，按品阶色画）与名字本身；词缀缺文案时前缀为空，不显示键名。 */
export function entityNameParts(source: NameSource, copy: CopyLookup = installed ?? NO_COPY): { readonly affix: string; readonly base: string } {
  const key = source.affixNameKey ?? "";
  return { affix: key !== "" && copy.has(key) ? `${copy.lookup(key)}·` : "", base: baseName(source, copy) };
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

/** 词缀前缀的颜色（总指挥 2026-12-26）：稀有怪取稀有色，精英与其他取精英色（颜色来自 tokens 的 --world-rare、--world-elite）。 */
export function affixColor(rank: MonsterRank, colors: { readonly rare: number; readonly elite: number }): number {
  return rank === MonsterRank.RARE ? colors.rare : colors.elite;
}
