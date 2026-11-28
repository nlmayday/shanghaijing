import { ErrorCode } from "../gen/shj/v1/common_pb";
import type { CopyKey } from "./index";

// 服务端错误码 → 文案键。面向玩家的文案只在客户端（AGENTS.md §5）。
// 新增错误码时这里必须补一行，errors.test.ts 会检查覆盖。
const ERROR_COPY: Readonly<Record<ErrorCode, CopyKey>> = {
  [ErrorCode.UNSPECIFIED]: "loc.err.unspecified",
  [ErrorCode.INVALID_ARGUMENT]: "loc.err.invalid_argument",
  [ErrorCode.NOT_IMPLEMENTED]: "loc.err.not_implemented",
  [ErrorCode.VERSION_INCOMPATIBLE]: "loc.err.version_incompatible",
  [ErrorCode.INTERNAL]: "loc.err.internal",
};

export function errorCopyKey(code: ErrorCode): CopyKey {
  return ERROR_COPY[code] ?? "loc.err.unknown";
}
