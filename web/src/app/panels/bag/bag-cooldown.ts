// 物品冷却（P2-A16 药品共享冷却、P2-C12 显示）：冷却列表与技能共用（SelfState.cooldowns、CooldownSync），
// 物品的键是 "group:" + 冷却组（StackView.cooldown_group）。按服务端绝对到期时刻算剩余，客户端不自己计时。
import type { BagItem } from "./bag-model";

export interface CooldownEntry {
  readonly readyAtUnixMs: number;
  readonly totalMs: number;
}

export interface ItemCooldown {
  readonly leftMs: number;
  readonly totalMs: number;
}

const GROUP_PREFIX = "group:";
/** 剩余按这个粒度向上取整，避免每帧都因数值变化重绘（与技能键相同）。 */
const STEP_MS = 100;

export function groupCooldown(cooldowns: ReadonlyMap<string, CooldownEntry>, group: string, serverNowMs: number | null): ItemCooldown | undefined {
  if (group === "" || serverNowMs === null) return undefined;
  const cd = cooldowns.get(`${GROUP_PREFIX}${group}`);
  if (cd === undefined) return undefined;
  const raw = cd.readyAtUnixMs - serverNowMs;
  return raw <= 0 ? undefined : { leftMs: Math.ceil(raw / STEP_MS) * STEP_MS, totalMs: cd.totalMs };
}

/** 给有冷却组的物品挂上当前冷却；没有冷却组或不在冷却中的物品原样返回。 */
export function withCooldowns(items: readonly BagItem[], cooldownOf: (group: string) => ItemCooldown | undefined): readonly BagItem[] {
  return items.map((i) => {
    if (i.cooldownGroup === undefined) return i;
    const cooldown = cooldownOf(i.cooldownGroup);
    return cooldown === undefined ? i : { ...i, cooldown };
  });
}
