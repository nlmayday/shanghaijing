// 资产命令的描述与构造（P2-C01）：面板只说“哪个按钮、什么操作、涉及哪些对象、命令体”，
// request_id、配置哈希、客户端构建由会话填（AssetCommand.request_id 须与信封一致，asset.proto）。
import { create } from "@bufbuild/protobuf";
import { AssetCommandSchema, type AssetCommand, type ExpectedVersion } from "../../gen/shj/v1/asset_pb";
import type { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import type { KnownPayload } from "../../net";

/** 构造上行负载时会话给的上下文。 */
export interface CommandContext {
  readonly requestId: string;
  readonly configHash: string;
  readonly clientBuild: string;
}

export interface AssetCommandSpec {
  /** 按钮键：同一个键同时只有一条命令（重复点击合并成一条）。 */
  readonly key: string;
  readonly operation: AssetOperation;
  /** 涉及的实例、堆叠、容器、条目 ID：任何一个被占用时不能提交。 */
  readonly targetIds: readonly string[];
  /** 用会话给的 request_id 构造上行负载；拾取等不走 AssetCommand 的命令也从这里给。 */
  readonly build: (ctx: CommandContext) => KnownPayload;
}

export type AssetCommandBody = Exclude<AssetCommand["body"], { case: undefined }>;

/** 走 AssetCommand（信封 1000）的命令。expectedVersions 是客户端看到的版本（服务端视图里的 version 原值）。 */
export function assetCommandSpec(
  key: string,
  operation: AssetOperation,
  targetIds: readonly string[],
  body: AssetCommandBody,
  expectedVersions: readonly ExpectedVersion[] = [],
): AssetCommandSpec {
  return {
    key,
    operation,
    targetIds,
    build: (ctx) => ({
      case: "assetCommand",
      value: create(AssetCommandSchema, {
        requestId: ctx.requestId,
        operation,
        targetIds: [...targetIds],
        expectedVersions: [...expectedVersions],
        configHashSeen: ctx.configHash,
        clientBuild: ctx.clientBuild,
        body,
      }),
    }),
  };
}
