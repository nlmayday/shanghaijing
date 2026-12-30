// 用 GM 把前置主线走完（P2-C16 第 13 步：MQ105 的前置 mq101–mq104）。GM 设任务状态一次只走状态机的一条边
// （AVAILABLE→ACTIVE、ACTIVE→COMPLETABLE、ACTIVE/COMPLETABLE→ABANDONED），交任务要结算资产、GM 不做（后端 2026-12-31）：
// 每条没完成的前置先 GM 接、GM 填满目标，再让客户端到交付 NPC 那里正常交（正式的交任务命令）。
import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { inspect, setQuest } from "./gm";
import { npcStand, questRow } from "./npc";

export interface ChainQuest {
  readonly questId: string;
  /** 交付 NPC（quests.yaml submit_npc_id）。 */
  readonly submitNpc: string;
}

/** 青丘主线 mq101–mq104（quests.yaml 的 prerequisites 顺序与 submit_npc_id）。 */
export const QINGQIU_MAIN_TO_MQ104: readonly ChainQuest[] = [
  { questId: "mq101", submitNpc: "npc_qh_01" },
  { questId: "mq102", submitNpc: "npc_wl_02" },
  { questId: "mq103", submitNpc: "npc_qh_04" },
  { questId: "mq104", submitNpc: "npc_qh_02" },
];

const STATE_MS = 15_000;
const stateOf = async (request: APIRequestContext, characterId: string, questId: string): Promise<string> => (await inspect(request, characterId)).quests.get(questId) ?? "";
const is = (state: string, name: string): boolean => state.endsWith(name);

async function expectState(request: APIRequestContext, characterId: string, questId: string, name: string): Promise<void> {
  await expect.poll(() => stateOf(request, characterId, questId), { timeout: STATE_MS, message: `${questId} 到 ${name}` }).toMatch(new RegExp(`${name}$`, "u"));
}

/** 按顺序把每条前置走到 COMPLETED；已经在 ACTIVE 或 COMPLETABLE 的跳过对应那一步。 */
export async function completeChain(page: Page, request: APIRequestContext, characterId: string, mapId: string, chain: readonly ChainQuest[]): Promise<void> {
  for (const q of chain) {
    let state = await stateOf(request, characterId, q.questId);
    if (is(state, "COMPLETED")) continue;
    if (!is(state, "ACTIVE") && !is(state, "COMPLETABLE")) {
      await setQuest(request, characterId, q.questId, "ACTIVE");
      await expectState(request, characterId, q.questId, "ACTIVE");
      state = await stateOf(request, characterId, q.questId);
    }
    if (is(state, "ACTIVE")) {
      await setQuest(request, characterId, q.questId, "COMPLETABLE");
      await expectState(request, characterId, q.questId, "COMPLETABLE");
    }
    await questRow(page, npcStand(mapId, q.submitNpc), "可交付");
    await expectState(request, characterId, q.questId, "COMPLETED");
  }
}
