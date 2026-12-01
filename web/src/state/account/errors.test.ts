import { describe, expect, it } from "vitest";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { hasCopy } from "../../i18n";
import { classifyError, makeAccountError, type FailureKind } from "./errors";

const EXPECTED: ReadonlyArray<readonly [ErrorCode, FailureKind]> = [
  [ErrorCode.AUTH_INVALID_CREDENTIALS, "invalid-credentials"],
  [ErrorCode.AUTH_ACCOUNT_LOCKED, "locked"],
  [ErrorCode.AUTH_DEVICE_RATE_LIMITED, "rate-limited"],
  [ErrorCode.AUTH_IP_RATE_LIMITED, "rate-limited"],
  [ErrorCode.AUTH_REGISTER_IP_RATE_LIMITED, "rate-limited"],
  [ErrorCode.RATE_LIMITED, "rate-limited"],
  [ErrorCode.AUTH_ACCOUNT_FROZEN, "frozen"],
  [ErrorCode.AUTH_REAL_NAME_REQUIRED, "real-name"],
  [ErrorCode.AUTH_REAL_NAME_FAILED, "real-name"],
  [ErrorCode.AUTH_REAL_NAME_REVIEW, "real-name"],
  [ErrorCode.AUTH_MINOR_TIME_RESTRICTED, "minor-restricted"],
  [ErrorCode.MAINTENANCE, "maintenance"],
  [ErrorCode.VERSION_INCOMPATIBLE, "version"],
  [ErrorCode.UNAVAILABLE, "unavailable"],
  [ErrorCode.TIMEOUT, "unavailable"],
  [ErrorCode.AUTH_SESSION_INVALID, "session-expired"],
  [ErrorCode.AUTH_SESSION_REVOKED, "session-expired"],
  [ErrorCode.AUTH_TAKEOVER_EXPIRED, "takeover-expired"],
  [ErrorCode.ACCOUNT_NAME_LENGTH, "validation"],
  [ErrorCode.ACCOUNT_NAME_CHARSET, "validation"],
  [ErrorCode.ACCOUNT_PASSWORD_LENGTH, "validation"],
  [ErrorCode.ACCOUNT_PASSWORD_CHARSET, "validation"],
  [ErrorCode.CHARACTER_NAME_LENGTH, "validation"],
  [ErrorCode.CHARACTER_NAME_FORBIDDEN_CHAR, "validation"],
  [ErrorCode.CHARACTER_NAME_SENSITIVE, "validation"],
  [ErrorCode.CHARACTER_NAME_IMPERSONATION, "validation"],
  [ErrorCode.CHARACTER_NAME_LATIN_DIGIT, "validation"],
  [ErrorCode.CHARACTER_NAME_SYMBOL, "validation"],
  [ErrorCode.ACCOUNT_NAME_TAKEN, "name-taken"],
  [ErrorCode.CHARACTER_NAME_TAKEN, "name-taken"],
  [ErrorCode.CHARACTER_CLASS_INVALID, "character"],
  [ErrorCode.CHARACTER_CLASS_NOT_OPEN, "character"],
  [ErrorCode.CHARACTER_SLOTS_FULL, "character"],
  [ErrorCode.CHARACTER_NOT_FOUND, "character"],
  [ErrorCode.CHARACTER_ONLINE, "character"],
  [ErrorCode.AUTH_CHARACTER_SETTLING, "character"],
  [ErrorCode.WORLD_MAP_UNAVAILABLE, "unavailable"],
];

describe("账号错误码分类", () => {
  it.each(EXPECTED)("错误码 %i 对应状态 %s", (code, kind) => {
    expect(classifyError(code)).toBe(kind);
  });

  it("账号相关的几种登录失败原因互相区分", () => {
    const kinds = [
      ErrorCode.AUTH_INVALID_CREDENTIALS,
      ErrorCode.AUTH_ACCOUNT_LOCKED,
      ErrorCode.AUTH_DEVICE_RATE_LIMITED,
      ErrorCode.AUTH_ACCOUNT_FROZEN,
      ErrorCode.MAINTENANCE,
      ErrorCode.VERSION_INCOMPATIBLE,
    ].map(classifyError);
    expect(new Set(kinds).size).toBe(kinds.length);
  });

  it("makeAccountError 带出状态、文案键与字段路径，文案键有对应文案", () => {
    const err = makeAccountError(ErrorCode.CHARACTER_NAME_TAKEN, ["name"], false);
    expect(err.kind).toBe("name-taken");
    expect(err.copyKey).toBe("loc.err.character_name_taken");
    expect(err.fieldPaths).toEqual(["name"]);
    expect(err.transport).toBe(false);
    expect(hasCopy(err.copyKey)).toBe(true);
  });
});
