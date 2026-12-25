// NPC 菜单里的不可用原因（总指挥 2026-12-08）：每个原因一个行尾短标签和一句完整原因（悬停提示里显示）。
// 打开菜单不涉及资产，不复用资产命令的错误文案（那些写“物品和灵石没有变化”），用菜单自己的一套。
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { t } from "../../../i18n";
import { tn, type NpcMenuCopyKey } from "../../../i18n/npc-menu";

export interface BlockCopy {
  readonly tag: string;
  readonly text: string;
}

type BlockName = "out_of_range" | "combat" | "dead" | "channeling" | "pending" | "busy" | "gone" | "timeout" | "other";

const BY_CODE: ReadonlyMap<ErrorCode, BlockName> = new Map([
  [ErrorCode.WORLD_NPC_OUT_OF_RANGE, "out_of_range"],
  [ErrorCode.WORLD_IN_COMBAT, "combat"],
  [ErrorCode.WORLD_ENTITY_DEAD, "dead"],
  [ErrorCode.WORLD_CHANNELING, "channeling"],
  [ErrorCode.ASSET_PENDING, "pending"],
  [ErrorCode.WORLD_BUSY, "busy"],
  [ErrorCode.WORLD_TARGET_NOT_FOUND, "gone"],
  // 客户端等回复超时（npc-interaction 用 UNSPECIFIED 表示，服务端不会回这个码）。
  [ErrorCode.UNSPECIFIED, "timeout"],
]);

/** 挡住原因的键（都不带参数；任务门槛那几个带节点数的键不在这里）。 */
type BlockKey = Extract<NpcMenuCopyKey, `loc.ui.npc.block.${string}`>;

const pair = (tag: BlockKey, text: BlockKey): BlockCopy => ({ tag: tn(tag), text: tn(text) });

/** 错误码 → 短标签与完整原因；没列到的码用“暂不可用”。 */
export function blockCopy(code: ErrorCode): BlockCopy {
  const name = BY_CODE.get(code) ?? "other";
  return pair(`loc.ui.npc.block.${name}.tag`, `loc.ui.npc.block.${name}.text`);
}

/** 打开菜单失败时窗口里的错误文案。 */
export const npcErrorText = (code: ErrorCode): string => blockCopy(code).text;

/** 客户端还接不上的服务：全游戏统一的“未开放”小标与说明（WINDOW_SPEC 第 17 节，总指挥 2026-12-25）。 */
export const NPC_SOON = (): BlockCopy => ({ tag: t("loc.ui.common.unopened.tag"), text: t("loc.ui.common.unopened.text") });
