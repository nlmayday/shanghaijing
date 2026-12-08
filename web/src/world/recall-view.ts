// 回城读条的 HUD 状态（P2-C10，UI-HUD-007 回城部分）：把状态层里服务端给的读条、打断结果、回城冷却
// 换成 HUD 的 HudRecall。只换算时刻（服务端毫秒 → 本地 performance.now 毫秒），读条时长与冷却都不算。
import config from "../app/panels/hud/hud-config.json";
import type { HudRecall, RecallInterrupt, RecallVia } from "../app/panels/hud/hud-types";
import { ChannelInterruptReason, ChannelKind } from "../gen/shj/v1/world_progress_pb";
import type { SelfStatus } from "../state/world/types";

export type RecallSource = Pick<SelfStatus, "channel" | "recallReadyAtUnixMs" | "lastChannelEnd">;

/** 占回城条的读条种类：回城键与归营符；物品读条另有显示。 */
const RECALL_KINDS: ReadonlySet<ChannelKind> = new Set([ChannelKind.RECALL, ChannelKind.CAMP_TALISMAN]);

const REASONS: Readonly<Partial<Record<ChannelInterruptReason, RecallInterrupt>>> = {
  [ChannelInterruptReason.DAMAGE]: "damage",
  [ChannelInterruptReason.MOVE]: "move",
  [ChannelInterruptReason.CAST]: "cast",
  [ChannelInterruptReason.CANCEL]: "cancel",
  [ChannelInterruptReason.CONTROL]: "control",
  [ChannelInterruptReason.DEATH]: "death",
  [ChannelInterruptReason.MAP_CHANGE]: "map_change",
};

/** 归营符的读条在 HUD 上写“归营”；回城键不带 via。 */
const viaOf = (kind: ChannelKind): { readonly via?: RecallVia } => (kind === ChannelKind.CAMP_TALISMAN ? { via: "talisman" } : {});

/** 同一时刻的服务端毫秒估计、本地 performance.now 毫秒，以及状态层最新的服务端 tick 与 tick 频率。 */
export interface RecallClock {
  readonly serverNowMs: number;
  readonly localNowMs: number;
  readonly tick: number;
  readonly tickHz: number;
}

const MS_PER_S = 1000;

/**
 * 服务端时刻未知（0）时不显示。优先级：进行中的读条 > 刚被打断（冷却未到，或没有冷却时结束后
 * recallNoticeMs 内）> 冷却。读条完成不留提示。
 */
export function recallViewOf(src: RecallSource, clock: RecallClock): HudRecall | null {
  const { serverNowMs, localNowMs } = clock;
  if (serverNowMs <= 0) return null;
  const local = (serverMs: number): number => Math.round((localNowMs + serverMs - serverNowMs) / config.recallRoundMs) * config.recallRoundMs;
  const ch = src.channel;
  if (ch !== null && RECALL_KINDS.has(ch.kind)) {
    return { state: "channeling", startedAtMs: local(Number(ch.startedAtUnixMs)), endsAtMs: local(Number(ch.endsAtUnixMs)), ...viaOf(ch.kind) };
  }
  const end = src.lastChannelEnd;
  if (end?.outcome === "interrupted" && RECALL_KINDS.has(end.kind)) {
    const cooling = end.cooldownReadyAtUnixMs > serverNowMs;
    const fresh = clock.tickHz > 0 && ((clock.tick - end.tick) * MS_PER_S) / clock.tickHz < config.recallNoticeMs;
    if (cooling || fresh) {
      return { state: "interrupted", reason: REASONS[end.reason] ?? "cancel", cooldownEndsAtMs: cooling ? local(end.cooldownReadyAtUnixMs) : 0, resumed: false, ...viaOf(end.kind) };
    }
  }
  if (src.recallReadyAtUnixMs > serverNowMs) return { state: "cooldown", cooldownEndsAtMs: local(src.recallReadyAtUnixMs) };
  return null;
}
