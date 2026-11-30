// 进入世界：连接握手 → EnterWorldRequest → 首个快照；成功后交接给世界页。
// 任何一步失败都关闭连接、释放数据源并带错误码返回，由选角页提示；不在这里重试，也不碰建角接口。
import { create } from "@bufbuild/protobuf";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { EnterWorldRequestSchema } from "../gen/shj/v1/world_pb";
import type { CopyKey } from "../i18n";
import { describeError, type Clock, type ConnectionState, type NetClient } from "../net";
import type { WorldFeed } from "./feed";
import { setHandoff } from "./handoff";

export interface EnterWorldDeps {
  readonly net: NetClient;
  readonly characterId: string;
  readonly createFeed: (net: NetClient) => WorldFeed;
  readonly clock: Clock;
  readonly timeoutMs: number;
  /** 客户端已缓存的地图内容哈希，可为空。 */
  readonly mapContentHash: string;
}

export type EnterWorldResult = { readonly ok: true } | { readonly ok: false; readonly copyKey: CopyKey; readonly code: number | null };

type Failure = Extract<EnterWorldResult, { ok: false }>;

const FAILED_STATUSES: ReadonlySet<ConnectionState["status"]> = new Set([
  "reconnecting",
  "gave-up",
  "session-lost",
  "upgrade-required",
  "closed",
]);

function failureOf(code: number): Failure {
  return { ok: false, code, copyKey: describeError(code).copyKey };
}

function failureFromState(state: ConnectionState): Failure {
  if (state.errorCode !== undefined) return failureOf(state.errorCode);
  // 握手阶段的版本不兼容只带文案键，不带错误码。
  if (state.status === "upgrade-required") return failureOf(ErrorCode.VERSION_INCOMPATIBLE);
  return failureOf(ErrorCode.UNAVAILABLE);
}

export function enterWorld(deps: EnterWorldDeps): Promise<EnterWorldResult> {
  const { net, clock } = deps;
  // 先绑定下行再连接：快照随时可能先于任何后续订阅到达。
  const feed = deps.createFeed(net);
  return new Promise<EnterWorldResult>((resolve) => {
    let settled = false;
    let requestId: string | null = null;
    const cleanups: (() => void)[] = [];

    const finish = (result: EnterWorldResult): void => {
      if (settled) return;
      settled = true;
      cleanups.forEach((fn) => fn());
      if (result.ok) {
        setHandoff({ net, feed, characterId: deps.characterId });
      } else {
        feed.dispose();
        net.disconnect();
      }
      resolve(result);
    };

    const onState = (state: ConnectionState): void => {
      if (state.status === "online" && requestId === null) {
        requestId = net.sendIntent({
          case: "enterWorldRequest",
          value: create(EnterWorldRequestSchema, { mapContentHash: deps.mapContentHash }),
        });
        return;
      }
      if (FAILED_STATUSES.has(state.status)) finish(failureFromState(state));
    };

    const timer = clock.setTimeout(() => finish(failureOf(ErrorCode.TIMEOUT)), deps.timeoutMs);
    cleanups.push(() => clock.clearTimeout(timer));
    cleanups.push(
      net.subscribeDownlink((message) => {
        if (requestId === null || message.requestId !== requestId) return;
        if (message.envelope.payload.case === "error") finish(failureOf(message.envelope.payload.value.code));
      }),
    );
    cleanups.push(
      feed.store.subscribe(() => {
        if (feed.store.get().phase === "ready") finish({ ok: true });
      }),
    );
    cleanups.push(net.subscribeState(onState));
    cleanups.push(
      net.subscribeIssues((issue) => {
        if (issue.requestId === requestId) finish(failureOf(issue.kind === "unknown" ? ErrorCode.TIMEOUT : ErrorCode.UNAVAILABLE));
      }),
    );
    net.connect();
  });
}
