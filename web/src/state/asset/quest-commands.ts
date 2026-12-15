// 任务命令（B13）：放弃只带任务 ID；能不能放弃（主线 QUEST_ABANDON_NOT_ALLOWED、任务不在进行中 QUEST_NOT_ACTIVE）由服务端判定，客户端不预判。
import { create } from "@bufbuild/protobuf";
import { QuestAbandonSchema } from "../../gen/shj/v1/asset_commands_pb";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { assetCommandSpec, type AssetCommandSpec } from "./command";

export function questAbandonSpec(questId: string): AssetCommandSpec {
  const body = { case: "questAbandon", value: create(QuestAbandonSchema, { questId }) } as const;
  return assetCommandSpec(`quest-abandon:${questId}`, AssetOperation.QUEST_ABANDON, [], body, []);
}
