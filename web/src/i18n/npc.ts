// NPC 名与服务名的取用（P2-C14）：文案表 zh-CN-npc.ts 单独成包，随世界分包加载。
// NPC 外观只带 npc_id（EntityAppearance.npc_id，名字为空），名字键按 npc_id 推出；没有文案时显示通用名，不显示键名。
import type { NpcServiceType } from "../gen/shj/v1/world_npc_pb";
import { zhCNNpc } from "./locales/zh-CN-npc";

const table: Readonly<Record<string, string>> = zhCNNpc;
const NPC_PREFIX = /^npc_/u;
const GENERIC_NAME = "loc.npc.generic.name";

/** 服务类型 → 通用名键。按 world_npc.proto 的 NpcServiceType 取值（i18n 不引生成代码的常量，只引类型）。 */
const TYPE_KEYS: Readonly<Record<number, string>> = {
  1: "loc.npc.svc_type.shop",
  2: "loc.npc.svc_type.warehouse",
  3: "loc.npc.svc_type.market",
  4: "loc.npc.svc_type.forge",
  5: "loc.npc.svc_type.soul_repair",
  6: "loc.npc.svc_type.transport",
  7: "loc.npc.svc_type.quest",
  8: "loc.npc.svc_type.buyback",
};

export function hasNpcCopy(key: string): boolean {
  return Object.prototype.hasOwnProperty.call(table, key);
}

const copy = (key: string): string => (hasNpcCopy(key) ? (table[key] ?? "") : "");

/** npc_id → 名字键：去掉 npc_ 前缀，loc.npc.<名>.name。 */
export function npcNameKey(npcId: string): string {
  return `loc.npc.${npcId.replace(NPC_PREFIX, "")}.name`;
}

/** NPC 显示名；没有文案时为通用名“NPC”。 */
export function npcName(npcId: string): string {
  const key = npcNameKey(npcId);
  return npcId !== "" && hasNpcCopy(key) ? copy(key) : copy(GENERIC_NAME);
}

/** 服务名：菜单给的名字键有文案用它，否则按服务类型的通用名。 */
export function serviceName(nameKey: string, type: NpcServiceType): string {
  if (nameKey !== "" && hasNpcCopy(nameKey)) return copy(nameKey);
  return copy(TYPE_KEYS[type] ?? GENERIC_NAME);
}

/** npc_id → 招呼语键：loc.npc.<名>.greet（配置里有台词时在 NPC 文案表补）。 */
export function npcGreetingKey(npcId: string): string {
  return `loc.npc.${npcId.replace(NPC_PREFIX, "")}.greet`;
}

/** NPC 招呼语；没有台词时为空串，由菜单用通用一句。 */
export function npcGreeting(npcId: string): string {
  return npcId === "" ? "" : copy(npcGreetingKey(npcId));
}
