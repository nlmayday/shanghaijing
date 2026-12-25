// 一键跳过强制教学（P2-B15；14 §7.2）：资产命令 TUTORIAL_SKIP，只带流程 ID。
// 能否跳过、跳过发什么都由服务端定（跳过资格在 TutorialStepUpdate.skip_offer，到手清单在结果的 grants）。
import { create } from "@bufbuild/protobuf";
import { TutorialSkipSchema } from "../../gen/shj/v1/asset_commands_pb";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { assetCommandSpec, type AssetCommandSpec } from "./command";

export function tutorialSkipSpec(flowId: string): AssetCommandSpec {
  const body = { case: "tutorialSkip", value: create(TutorialSkipSchema, { flowId }) } as const;
  return assetCommandSpec(`tutorial-skip:${flowId}`, AssetOperation.TUTORIAL_SKIP, [], body);
}
