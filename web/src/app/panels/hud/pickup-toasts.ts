// 拾取提示（总指挥 2026-12-14）：成功拾取后在技能栏上方显示“获得 X ×N”，品质色，约 2 秒淡出，
// 最多叠 3 行，与最后一行同名同品质的连续获得合并数量。时长与行数是表现参数，来自 hud-config.json。
import type { QualityId } from "../../../ui/types";

export interface Gain {
  readonly name: string;
  readonly quality: QualityId | null;
  readonly count: number;
}

export interface GainToast extends Gain {
  readonly id: number;
  /** 到期时刻（与 now 同一时基，毫秒）。 */
  readonly untilMs: number;
}

const sameKind = (a: Gain, b: Gain): boolean => a.name === b.name && a.quality === b.quality;

/** 并入一批新获得：与最后一行同物合并、刷新到期；否则另起一行，超出 max 行挤掉最早的。不改原数组。 */
export function addGains(list: readonly GainToast[], gains: readonly Gain[], nowMs: number, ttlMs: number, max: number): readonly GainToast[] {
  // 已到期的先去掉：不让淡出后的行被同物“复活”。
  let next = visibleGains(list, nowMs);
  for (const g of gains) {
    const last = next[next.length - 1];
    if (last !== undefined && sameKind(last, g)) {
      next = [...next.slice(0, -1), { ...last, count: last.count + g.count, untilMs: nowMs + ttlMs }];
    } else {
      const id = (last?.id ?? 0) + 1;
      next = [...next, { id, name: g.name, quality: g.quality, count: g.count, untilMs: nowMs + ttlMs }].slice(-max);
    }
  }
  return next;
}

/** 此刻还在显示的行。 */
export function visibleGains(list: readonly GainToast[], nowMs: number): readonly GainToast[] {
  return list.filter((t) => t.untilMs > nowMs);
}
