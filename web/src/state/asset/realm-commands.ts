// 境界命令（B09）：突破只带目标节点；修为是否够、开关是否开着由服务端判定（拒绝码 REALM_BREAKTHROUGH_DISABLED、
// CULTIVATION_INSUFFICIENT、ASSET_STALE_VERSION），客户端不预判。
import { create } from "@bufbuild/protobuf";
import { RealmBreakthroughSchema } from "../../gen/shj/v1/asset_commands_pb";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { assetCommandSpec, type AssetCommandSpec } from "./command";

export function breakthroughSpec(targetNode: number): AssetCommandSpec {
  const body = { case: "realmBreakthrough", value: create(RealmBreakthroughSchema, { targetNode }) } as const;
  return assetCommandSpec(`breakthrough:${targetNode}`, AssetOperation.REALM_BREAKTHROUGH, [], body, []);
}
