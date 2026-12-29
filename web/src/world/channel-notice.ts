// 服务端读条被打断的屏幕提示（总指挥 2026-12-29）：回城与归营符由回城条（recall-view）显示，这里只管物品读条与持续观察。
// 原因取服务端的 ChannelInterrupted.reason；主动取消不提示。
// 回城与归营符读完（ChannelCompleted）提示“已回城”（总指挥 2026-12-29）：读条条读完直接消失，落地要有一句确认。
import { ChannelInterruptReason, ChannelKind, type ChannelCompleted, type ChannelInterrupted } from "../gen/shj/v1/world_progress_pb";
import { lookupCopy } from "../i18n";
import { th } from "../i18n/hud";

/** 种类对应的整句（原因填进 {reason}）。 */
const KIND_TEXT: Readonly<Partial<Record<ChannelKind, (reason: string) => string>>> = {
  [ChannelKind.ITEM_USE]: (reason) => th("loc.ui.hud.channel.interrupted.item_use", { reason }),
  [ChannelKind.OBSERVE]: (reason) => th("loc.ui.hud.channel.interrupted.observe", { reason }),
};

const REASON_KEYS: Readonly<Partial<Record<ChannelInterruptReason, string>>> = {
  [ChannelInterruptReason.DAMAGE]: "loc.ui.hud.recall.reason.damage",
  [ChannelInterruptReason.MOVE]: "loc.ui.hud.recall.reason.move",
  [ChannelInterruptReason.CAST]: "loc.ui.hud.recall.reason.cast",
  [ChannelInterruptReason.CONTROL]: "loc.ui.hud.recall.reason.control",
  [ChannelInterruptReason.DEATH]: "loc.ui.hud.recall.reason.death",
  [ChannelInterruptReason.MAP_CHANGE]: "loc.ui.hud.recall.reason.map_change",
  [ChannelInterruptReason.OUT_OF_RANGE]: "loc.ui.hud.channel.reason.out_of_range",
  [ChannelInterruptReason.TARGET_LOST]: "loc.ui.hud.channel.reason.target_lost",
};

/** 自己的物品读条或持续观察被打断时的提示文案；不需要提示时为 null。 */
export function channelInterruptNotice(ev: ChannelInterrupted, selfId: bigint): string | null {
  if (ev.entityId !== selfId || ev.reason === ChannelInterruptReason.CANCEL) return null;
  const text = KIND_TEXT[ev.kind];
  if (text === undefined) return null;
  const reasonKey = REASON_KEYS[ev.reason];
  return reasonKey === undefined ? th("loc.ui.hud.channel.interrupted_plain") : text(lookupCopy(reasonKey));
}

/** 读完提示“已回城”的读条种类：回城键与归营符。 */
const ARRIVE_KINDS: ReadonlySet<ChannelKind> = new Set([ChannelKind.RECALL, ChannelKind.CAMP_TALISMAN]);

/** 读完提示的文案与样式（落地是成功，不用“注意”黄框）。 */
export interface ChannelToast {
  readonly text: string;
  readonly kind: "success";
}

/** 自己的回城或归营符读完时的提示；别的读条完成不提示（物品结果另有回执）。 */
export function channelCompleteNotice(ev: ChannelCompleted, selfId: bigint): ChannelToast | null {
  return ev.entityId === selfId && ARRIVE_KINDS.has(ev.kind) ? { text: th("loc.ui.hud.recall.arrived"), kind: "success" } : null;
}
