import { describe, expect, it } from "vitest";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { describeError, disconnectAction } from "./errors";

const UNKNOWN_CODE = 9876;

describe("服务端错误码映射", () => {
  it("已知错误码映射到各自的文案键，并带上错误码", () => {
    expect(describeError(ErrorCode.SKILL_ON_COOLDOWN)).toEqual({
      code: ErrorCode.SKILL_ON_COOLDOWN,
      copyKey: "loc.err.skill_on_cooldown",
      known: true,
    });
  });

  it("未知错误码用通用文案，并带上错误码，供界面一并显示", () => {
    expect(describeError(UNKNOWN_CODE)).toEqual({ code: UNKNOWN_CODE, copyKey: "loc.err.unknown", known: false });
  });
});

describe("断开与握手错误的处理方式", () => {
  it("版本不兼容：升级；会话失效、吊销、顶号过期：会话失效；其余：重连", () => {
    expect(disconnectAction(ErrorCode.VERSION_INCOMPATIBLE)).toBe("upgrade");
    for (const c of [ErrorCode.AUTH_SESSION_INVALID, ErrorCode.AUTH_SESSION_REVOKED, ErrorCode.AUTH_TAKEOVER_EXPIRED, ErrorCode.CHARACTER_LEASE_HELD]) {
      expect(disconnectAction(c)).toBe("session-lost");
    }
    for (const c of [ErrorCode.AUTH_TICKET_USED, ErrorCode.AUTH_TICKET_EXPIRED, ErrorCode.MAINTENANCE, ErrorCode.INTERNAL, UNKNOWN_CODE]) {
      expect(disconnectAction(c)).toBe("reconnect");
    }
  });
});
