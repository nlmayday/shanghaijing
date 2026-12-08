// 回城读条的 HUD 状态（P2-C10，UI-HUD-007 回城部分）：把状态层里服务端给的读条、打断结果、回城冷却
// 换成 HUD 的 HudRecall。只换算时刻（服务端毫秒 → 本地 performance.now 毫秒），读条时长与冷却都不算。
import config from "../app/panels/hud/hud-config.json";
import type { HudRecall, RecallInterrupt } from "../app/panels/hud/hud-types";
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

/**
 * serverNowMs 与 localNowMs 是同一时刻的服务端估计与本地时刻；服务端时刻未知（0）时不显示。
 * 优先级：进行中的读条 > 刚被打断（冷却未到）> 冷却。
 */
export function recallViewOf(src: RecallSource, serverNowMs: number, localNowMs: number): HudRecall | null {
  if (serverNowMs <= 0) return null;
  const local = (serverMs: number): number => Math.round((localNowMs + serverMs - serverNowMs) / config.recallRoundMs) * config.recallRoundMs;
  const ch = src.channel;
  if (ch !== null && RECALL_KINDS.has(ch.kind)) {
    return { state: "channeling", startedAtMs: local(Number(ch.startedAtUnixMs)), endsAtMs: local(Number(ch.endsAtUnixMs)) };
  }
  const end = src.lastChannelEnd;
  if (end?.outcome === "interrupted" && RECALL_KINDS.has(end.kind) && end.cooldownReadyAtUnixMs > serverNowMs) {
    return { state: "interrupted", reason: REASONS[end.reason] ?? "cancel", cooldownEndsAtMs: local(end.cooldownReadyAtUnixMs), resumed: false };
  }
  if (src.recallReadyAtUnixMs > serverNowMs) return { state: "cooldown", cooldownEndsAtMs: local(src.recallReadyAtUnixMs) };
  return null;
}
