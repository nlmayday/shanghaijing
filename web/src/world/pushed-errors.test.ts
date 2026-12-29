// 世界里服务端主动推送的错误（request_id 为空）：出口被挡、交接被打断、过图与回城失败或超时复原（ISS-395）。
// 以前没人订阅、玩家什么都看不到；现在一律出提示，超时这一条换成“已回到原处”的专门文案。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EnvelopeSchema } from "../gen/shj/v1/common_pb";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import type { DownlinkMessage } from "../net";
import { errorCopyKey } from "../i18n/errors";
import { lookupCopy } from "../i18n";
import "../i18n/locales/zh-CN-world-late";
import { pushedErrorCopyKey, watchPushedErrors } from "./pushed-errors";

const errorMsg = (kind: DownlinkMessage["kind"], requestId: string, code: ErrorCode): DownlinkMessage => ({
  kind,
  requestId,
  envelope: create(EnvelopeSchema, { payload: { case: "error", value: { code, detail: "", fieldPaths: [] } } }) as unknown as DownlinkMessage["envelope"],
});

function setup(repeatMs = 0) {
  const notices: string[] = [];
  const listeners: ((m: DownlinkMessage) => void)[] = [];
  const clock = { ms: 0 };
  const off = watchPushedErrors(
    (l) => {
      listeners.push(l);
      return () => listeners.splice(listeners.indexOf(l), 1);
    },
    (key) => notices.push(lookupCopy(key)),
    { repeatMs, now: () => clock.ms },
  );
  const deliver = (m: DownlinkMessage): void => [...listeners].forEach((l) => l(m));
  return { notices, deliver, off, listeners, clock };
}

describe("世界里主动推送的错误", () => {
  it("推送的超时用“传送超时，已回到原处”的专门文案，不用通用超时文案", () => {
    const key = pushedErrorCopyKey(ErrorCode.TIMEOUT);
    expect(key).toBe("loc.err.timeout.travel");
    expect(lookupCopy(key)).not.toBe(lookupCopy(errorCopyKey(ErrorCode.TIMEOUT)));
    expect(lookupCopy(key)).toMatch(/原处/u);
  });

  // 总指挥 2026-12-30 定稿：战斗中出口被挡或交接被打断（同一个码）、交接失败已回到原处，用具体文案。
  it("推送的战斗中用“不能离开此地，传送已取消”", () => {
    expect(pushedErrorCopyKey(ErrorCode.WORLD_IN_COMBAT)).toBe("loc.err.world_in_combat.travel");
    expect(lookupCopy("loc.err.world_in_combat.travel")).toBe("战斗中不能离开此地，传送已取消。脱离战斗后再试。");
  });

  it("推送的地图繁忙、服务不可用、内部错误都用“传送未完成，已回到原处”", () => {
    for (const code of [ErrorCode.WORLD_BUSY, ErrorCode.UNAVAILABLE, ErrorCode.INTERNAL]) expect(pushedErrorCopyKey(code)).toBe("loc.err.world_busy.travel");
    expect(lookupCopy("loc.err.world_busy.travel")).toBe("传送未完成，已回到原处。请稍后再试。");
  });

  it("其余推送的错误码用该码的通用文案", () => {
    expect(pushedErrorCopyKey(ErrorCode.WORLD_MAP_UNAVAILABLE)).toBe(errorCopyKey(ErrorCode.WORLD_MAP_UNAVAILABLE));
    expect(pushedErrorCopyKey(ErrorCode.BAG_FULL)).toBe(errorCopyKey(ErrorCode.BAG_FULL));
  });

  it("推送的错误出一条提示；对某个请求的应答不管（各自的发起方已经处理）", () => {
    const { notices, deliver } = setup();
    deliver(errorMsg("push", "", ErrorCode.TIMEOUT));
    deliver(errorMsg("response", "r1", ErrorCode.TIMEOUT));
    expect(notices).toEqual([lookupCopy("loc.err.timeout.travel")]);
  });

  it("会话失效类错误码不出提示（连接层会断开并显示）", () => {
    const { notices, deliver } = setup();
    deliver(errorMsg("push", "", ErrorCode.AUTH_SESSION_REVOKED));
    expect(notices).toEqual([]);
  });

  it("非错误的推送不出提示；退订后不再收", () => {
    const { notices, deliver, off, listeners } = setup();
    deliver({ kind: "push", requestId: "", envelope: create(EnvelopeSchema, {}) as unknown as DownlinkMessage["envelope"] });
    off();
    expect(listeners).toHaveLength(0);
    expect(notices).toEqual([]);
  });

  // 总指挥 2026-12-30：同一个错误码在间隔内只提示一次（间隔是参数，hud-config.json pushedErrorRepeatMs），贴着被挡的出口走时不刷屏。
  it("同一错误码在间隔内只提示一次，过了间隔再提示；不同错误码互不影响", () => {
    const { notices, deliver, clock } = setup(2000);
    const combat = lookupCopy(pushedErrorCopyKey(ErrorCode.WORLD_IN_COMBAT));
    const busy = lookupCopy(pushedErrorCopyKey(ErrorCode.WORLD_BUSY));
    deliver(errorMsg("push", "", ErrorCode.WORLD_IN_COMBAT));
    clock.ms = 1500;
    deliver(errorMsg("push", "", ErrorCode.WORLD_IN_COMBAT));
    deliver(errorMsg("push", "", ErrorCode.WORLD_BUSY));
    clock.ms = 1999;
    deliver(errorMsg("push", "", ErrorCode.WORLD_IN_COMBAT));
    clock.ms = 2000;
    deliver(errorMsg("push", "", ErrorCode.WORLD_IN_COMBAT));
    expect(notices).toEqual([combat, busy, combat]);
  });
});

