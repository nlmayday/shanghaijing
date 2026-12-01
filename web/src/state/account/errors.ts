import { ErrorCode } from "../../protocol/enums";
import type { CopyKey } from "../../i18n";
import { errorCopyKey } from "../../i18n/errors";

/** 界面据此决定怎么呈现失败：每个错误码对应且仅对应一种状态。 */
export type FailureKind =
  | "invalid-credentials"
  | "locked"
  | "rate-limited"
  | "frozen"
  | "real-name"
  | "minor-restricted"
  | "maintenance"
  | "version"
  | "unavailable"
  | "session-expired"
  | "takeover-expired"
  | "validation"
  | "name-taken"
  | "character"
  /** 选角时旧会话的角色一直没退出完，自动重试到上限仍未成功。 */
  | "settling-timeout"
  | "other";

export interface AccountError {
  readonly code: ErrorCode;
  readonly kind: FailureKind;
  readonly copyKey: CopyKey;
  readonly fieldPaths: readonly string[];
  /** 没拿到服务端应答（断网、超时、响应不可解析）。 */
  readonly transport: boolean;
}

const KINDS: Readonly<Partial<Record<ErrorCode, FailureKind>>> = {
  [ErrorCode.AUTH_INVALID_CREDENTIALS]: "invalid-credentials",
  [ErrorCode.AUTH_ACCOUNT_LOCKED]: "locked",
  [ErrorCode.AUTH_DEVICE_RATE_LIMITED]: "rate-limited",
  [ErrorCode.AUTH_IP_RATE_LIMITED]: "rate-limited",
  [ErrorCode.AUTH_REGISTER_IP_RATE_LIMITED]: "rate-limited",
  [ErrorCode.RATE_LIMITED]: "rate-limited",
  [ErrorCode.AUTH_ACCOUNT_FROZEN]: "frozen",
  [ErrorCode.AUTH_REAL_NAME_REQUIRED]: "real-name",
  [ErrorCode.AUTH_REAL_NAME_FAILED]: "real-name",
  [ErrorCode.AUTH_REAL_NAME_REVIEW]: "real-name",
  [ErrorCode.AUTH_MINOR_TIME_RESTRICTED]: "minor-restricted",
  [ErrorCode.MAINTENANCE]: "maintenance",
  [ErrorCode.VERSION_INCOMPATIBLE]: "version",
  [ErrorCode.UNAVAILABLE]: "unavailable",
  [ErrorCode.TIMEOUT]: "unavailable",
  [ErrorCode.WORLD_MAP_UNAVAILABLE]: "unavailable",
  [ErrorCode.AUTH_SESSION_INVALID]: "session-expired",
  [ErrorCode.AUTH_SESSION_REVOKED]: "session-expired",
  [ErrorCode.AUTH_TAKEOVER_EXPIRED]: "takeover-expired",
  [ErrorCode.ACCOUNT_NAME_LENGTH]: "validation",
  [ErrorCode.ACCOUNT_NAME_CHARSET]: "validation",
  [ErrorCode.ACCOUNT_PASSWORD_LENGTH]: "validation",
  [ErrorCode.ACCOUNT_PASSWORD_CHARSET]: "validation",
  [ErrorCode.CHARACTER_NAME_LENGTH]: "validation",
  [ErrorCode.CHARACTER_NAME_FORBIDDEN_CHAR]: "validation",
  [ErrorCode.CHARACTER_NAME_SENSITIVE]: "validation",
  [ErrorCode.CHARACTER_NAME_IMPERSONATION]: "validation",
  [ErrorCode.CHARACTER_NAME_LATIN_DIGIT]: "validation",
  [ErrorCode.CHARACTER_NAME_SYMBOL]: "validation",
  [ErrorCode.ACCOUNT_NAME_TAKEN]: "name-taken",
  [ErrorCode.CHARACTER_NAME_TAKEN]: "name-taken",
  [ErrorCode.CHARACTER_CLASS_INVALID]: "character",
  [ErrorCode.CHARACTER_CLASS_NOT_OPEN]: "character",
  [ErrorCode.CHARACTER_SLOTS_FULL]: "character",
  [ErrorCode.CHARACTER_NOT_FOUND]: "character",
  [ErrorCode.CHARACTER_ONLINE]: "character",
  [ErrorCode.AUTH_CHARACTER_SETTLING]: "character",
};

export function classifyError(code: ErrorCode): FailureKind {
  return KINDS[code] ?? "other";
}

/** 选角重试到上限后的提示：角色正在退出，请稍后再试。 */
export function settlingTimeoutError(): AccountError {
  return {
    code: ErrorCode.AUTH_CHARACTER_SETTLING,
    kind: "settling-timeout",
    copyKey: "loc.err.auth_character_settling_timeout",
    fieldPaths: [],
    transport: false,
  };
}

export function makeAccountError(code: ErrorCode, fieldPaths: readonly string[], transport: boolean): AccountError {
  return { code, kind: classifyError(code), copyKey: errorCopyKey(code), fieldPaths, transport };
}
