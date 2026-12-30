// 对话中的 NPC（总指挥 2026-12-31：对话时转向玩家，关掉对话后转回地图朝向）。服务菜单（含菜单里的任务对话）显示着，
// 或从它打开的商店、仓库、传送窗口还开着，就算在和它对话。
import { npcMenuShown, type NpcPhase } from "./npc-interaction";
import type { NpcWindowsContext } from "./use-npc-windows";

export function talkingNpcOf(phase: NpcPhase, open: ReadonlySet<string>, context: NpcWindowsContext): bigint | null {
  if (phase.kind !== "idle" && npcMenuShown(phase)) return phase.npcId;
  if (open.has("shop") && context.shop !== null) return context.shop.npcEntityId;
  if (open.has("warehouse") && context.warehouse !== null) return context.warehouse;
  if (open.has("teleport") && context.teleport !== null) return context.teleport;
  return null;
}
