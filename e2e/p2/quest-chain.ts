// 用 GM 把前置主线走完（P2-C16 第 13 步：MQ105 的前置 mq101–mq104）。GM 设任务状态一次只走状态机的一条边
// （AVAILABLE→ACTIVE、ACTIVE→COMPLETABLE、ACTIVE/COMPLETABLE→ABANDONED），交任务要结算资产、GM 不做（后端 2026-12-31）：
// 每条没完成的前置先 GM 接、GM 填满目标，再让客户端到交付 NPC 那里正常交（正式的交任务命令）。
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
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
const CONFIG = resolve(dirname(fileURLToPath(import.meta.url)), "..", "..", "data", "config", "quest");
const read = (file: string): string => readFileSync(resolve(CONFIG, file), "utf8");
/** 一行流式记录（`- {id: x, …}`，可能折行）从 id 那行起到下一条记录前的文字。 */
function recordOf(text: string, id: string): string {
  const lines = text.split("\n");
  const at = lines.findIndex((l) => l.startsWith(`- {id: ${id},`));
  if (at < 0) return "";
  const end = lines.findIndex((l, i) => i > at && l.startsWith("- "));
  return lines.slice(at, end < 0 ? undefined : end).join(" ");
}

/**
 * 这条任务里要玩家自己选的对话目标（objectives.yaml event_type CHOICE）由哪个 NPC 说（dialogue_refs.yaml speaker_npc_id）。
 * GM 填满目标时遇到没选的 CHOICE 会拒绝（GM_VALUE_OUT_OF_RANGE，选项必须玩家自己选，后端 2026-12-31），这种任务到 NPC 那里点选项。
 */
export function choiceNpcOf(questId: string): string | null {
  const ids = /objective_ids:\s*\[([^\]]*)\]/u.exec(recordOf(read("quests.yaml"), questId))?.[1]?.split(",").map((x) => x.trim()) ?? [];
  for (const id of ids) {
    const obj = recordOf(read("objectives.yaml"), id);
    if (!/event_type:\s*CHOICE\b/u.test(obj)) continue;
    const dialogue = /dialogue_id:\s*([a-z0-9_]+)/u.exec(obj)?.[1];
    const npc = dialogue === undefined ? undefined : /speaker_npc_id:\s*([a-z0-9_]+)/u.exec(recordOf(read("dialogue_refs.yaml"), dialogue))?.[1];
    if (npc !== undefined) return npc;
  }
  return null;
}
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
      const choiceNpc = choiceNpcOf(q.questId);
      // 对话选择目标：到 NPC 那里点“对话”行并选第一个选项（这几条的选项都不影响结果，affects_outcome false），目标完成后自动可交付。
      if (choiceNpc !== null) await questRow(page, npcStand(mapId, choiceNpc), "对话");
      else await setQuest(request, characterId, q.questId, "COMPLETABLE");
      await expectState(request, characterId, q.questId, "COMPLETABLE");
    }
    await questRow(page, npcStand(mapId, q.submitNpc), "可交付");
    await expectState(request, characterId, q.questId, "COMPLETED");
  }
}
