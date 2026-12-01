import { ErrorCode } from "../protocol/enums";
import type { CopyKey } from "./index";
import { zhCN } from "./locales/zh-CN";

// 服务端错误码 → 文案键。面向玩家的文案只在客户端（AGENTS.md §5）。
// 键按约定由错误码名得出：loc.err.<去掉 ERROR_CODE_ 前缀的小写名>（proto/shj/v1/errors.proto 文件头）。
// 不再逐条手写映射表（P2-S01）：错误码随协议增长，逐条表会让登录前必下的 session 分包跟着变大
// （DEC-2026-118③ 预算）。新增错误码时只需在文案表里补 loc.err.* 一行，errors.test.ts 检查覆盖。
const NAME_BY_CODE: ReadonlyMap<number, string> = new Map(Object.entries(ErrorCode).map(([name, code]): [number, string] => [code, name]));

function isCopyKey(key: string): key is CopyKey {
  return Object.prototype.hasOwnProperty.call(zhCN, key);
}

export function errorCopyKey(code: ErrorCode): CopyKey {
  const name = NAME_BY_CODE.get(code);
  const key = name === undefined ? "" : `loc.err.${name.toLowerCase()}`;
  return isCopyKey(key) ? key : "loc.err.unknown";
}
