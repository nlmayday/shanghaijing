// 任务命令（B13）：放弃只带任务 ID；能不能放弃（主线 QUEST_ABANDON_NOT_ALLOWED、任务不在进行中 QUEST_NOT_ACTIVE）由服务端判定，客户端不预判。
import { create } from "@bufbuild/protobuf";
import { DialogueChooseSchema, QuestAbandonSchema, QuestAcceptSchema, QuestPinSetSchema, QuestSubmitSchema } from "../../gen/shj/v1/asset_commands_pb";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { assetCommandSpec, type AssetCommandSpec } from "./command";

export function questAbandonSpec(questId: string): AssetCommandSpec {
  const body = { case: "questAbandon", value: create(QuestAbandonSchema, { questId }) } as const;
  return assetCommandSpec(`quest-abandon:${questId}`, AssetOperation.QUEST_ABANDON, [], body, []);
}

/** 在 NPC 处接取（P2-C08）：能不能接（节点门槛、任务栏上限等）由服务端判定，客户端不预判。 */
export function questAcceptSpec(questId: string, npcEntityId: bigint): AssetCommandSpec {
  const body = { case: "questAccept", value: create(QuestAcceptSchema, { questId, npcEntityId }) } as const;
  return assetCommandSpec(`quest-accept:${questId}`, AssetOperation.QUEST_ACCEPT, [], body, []);
}

/** 在 NPC 处交付（P2-C08）：本阶段没有可选奖励，reward_option_id 留空。 */
export function questSubmitSpec(questId: string, npcEntityId: bigint): AssetCommandSpec {
  const body = { case: "questSubmit", value: create(QuestSubmitSchema, { questId, npcEntityId }) } as const;
  return assetCommandSpec(`quest-submit:${questId}`, AssetOperation.QUEST_SUBMIT, [], body, []);
}

/** 手动置顶（P2-C22）：整份替换，按玩家要的顺序；空表清空。上限与非法 ID 由服务端判（QUEST_PIN_INVALID）。 */
export function questPinSetSpec(questIds: readonly string[]): AssetCommandSpec {
  const body = { case: "questPinSet", value: create(QuestPinSetSchema, { questIds: [...questIds] }) } as const;
  return assetCommandSpec("quest-pin", AssetOperation.QUEST_PIN_SET, [], body, []);
}

/** 置顶加在最后、取消置顶去掉，其余顺序不变。 */
export function nextPins(current: readonly string[], questId: string, pin: boolean): readonly string[] {
  const rest = current.filter((id) => id !== questId);
  return pin ? [...rest, questId] : rest;
}

/** 置顶顺序里和相邻的一条换位（dir -1 上移、1 下移）；到头或不在置顶里不动。 */
export function movePin(current: readonly string[], questId: string, dir: -1 | 1): readonly string[] {
  const i = current.indexOf(questId);
  const j = i + dir;
  if (i < 0 || j < 0 || j >= current.length) return current;
  const next = [...current];
  next[i] = current[j] as string;
  next[j] = questId;
  return next;
}

/** 对白选择（P2-S07f）：选了之后任务怎样推进由服务端判定，客户端不自己改任务状态。 */
export function dialogueChooseSpec(npcEntityId: bigint, dialogueId: string, optionId: string): AssetCommandSpec {
  const body = { case: "dialogueChoose", value: create(DialogueChooseSchema, { npcEntityId, dialogueId, optionId }) } as const;
  return assetCommandSpec(`dialogue-choose:${dialogueId}`, AssetOperation.DIALOGUE_CHOOSE, [], body, []);
}
