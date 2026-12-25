import type { AssetOperation } from "../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../protocol/enums";
import { hasCopy, type CopyKey } from "./index";

// 服务端错误码 → 文案键。面向玩家的文案只在客户端（AGENTS.md §5）。
// 键按约定由错误码名得出：loc.err.<去掉 ERROR_CODE_ 前缀的小写名>（proto/shj/v1/errors.proto 文件头）。
// 不再逐条手写映射表（P2-S01）：错误码随协议增长，逐条表会让登录前必下的 session 分包跟着变大
// （DEC-2026-118③ 预算）。新增错误码时只需在文案表里补 loc.err.* 一行，errors.test.ts 检查覆盖。
const NAME_BY_CODE: ReadonlyMap<number, string> = new Map(Object.entries(ErrorCode).map(([name, code]): [number, string] => [code, name]));

/** 主文案表与已登记的世界文案表里都算（游戏内错误码的文案随世界分包登记，首屏只有通用与账号类）。 */
function isCopyKey(key: string): key is CopyKey {
  return hasCopy(key);
}

export function errorCopyKey(code: ErrorCode): CopyKey {
  const name = NAME_BY_CODE.get(code);
  const key = name === undefined ? "" : `loc.err.${name.toLowerCase()}`;
  return isCopyKey(key) ? key : "loc.err.unknown";
}

/** 同一错误码按操作给更具体的文案（总指挥 2026-12-25：换装在战斗中被拒要写清楚）；没有专门文案时用通用的。 */
// 操作码写数值（ASSET_OPERATION_ITEM_EQUIP = 10、ITEM_UNEQUIP = 11），这个文件在首屏包里，不引入生成的枚举模块。
const OP_EQUIP = 10;
const OP_UNEQUIP = 11;
const BY_OPERATION: ReadonlyMap<string, string> = new Map([
  [`${ErrorCode.WORLD_IN_COMBAT}:${OP_EQUIP}`, "loc.err.world_in_combat.equip"],
  [`${ErrorCode.WORLD_IN_COMBAT}:${OP_UNEQUIP}`, "loc.err.world_in_combat.equip"],
]);

export function assetErrorCopyKey(code: ErrorCode, operation: AssetOperation): CopyKey {
  const key = BY_OPERATION.get(`${code}:${operation}`);
  return key !== undefined && hasCopy(key) ? (key as CopyKey) : errorCopyKey(code);
}
