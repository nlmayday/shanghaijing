// 服务端错误码在网络层的呈现与处理方式（05_technology/01 §7；AGENTS.md §5：文案在客户端）。
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import type { CopyKey } from "../i18n";
import { errorCopyKey } from "../i18n/errors";

export interface ErrorPresentation {
  /** 原始错误码；未知码也带上，界面在通用文案后附上它，方便排查。 */
  readonly code: number;
  readonly copyKey: CopyKey;
  readonly known: boolean;
}

export type DisconnectAction = "upgrade" | "session-lost" | "reconnect";

export function describeError(code: number): ErrorPresentation {
  const known = ErrorCode[code] !== undefined;
  return { code, copyKey: known ? errorCopyKey(code as ErrorCode) : "loc.err.unknown", known };
}

const SESSION_CODES: ReadonlySet<number> = new Set([
  ErrorCode.AUTH_SESSION_INVALID,
  ErrorCode.AUTH_SESSION_REVOKED,
  ErrorCode.AUTH_TAKEOVER_EXPIRED,
  // 本会话的新连接取代了这条连接（同一会话开了两个页面）：自动重连会让两个页面互相顶替（P1-B11、DEC-2026-132）。
  ErrorCode.CHARACTER_LEASE_HELD,
]);

/**
 * 握手错误或断开通知之后怎么办：版本不兼容与会话失效都不再自动重连；
 * 票据过期或已用只说明这张票不能再用，换新票据重连即可。
 */
export function disconnectAction(code: number): DisconnectAction {
  if (code === ErrorCode.VERSION_INCOMPATIBLE) return "upgrade";
  if (SESSION_CODES.has(code)) return "session-lost";
  return "reconnect";
}
