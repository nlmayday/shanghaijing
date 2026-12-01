// 连续普攻的节奏闸（P1-C18）：冷却以服务端下发的到期时刻为准，客户端只用来决定“现在提交会不会被拒”，不算冷却。
// 服务端持续普攻意图（P1-S07 AutoAttack）到位后，普攻节奏改由服务端驱动，这里只剩技能键使用。
import type { CooldownState } from "../state/world/types";

/** 该技能此刻（服务端 Unix 毫秒估计）是否还在冷却；没有记录或时间未知时不拦。 */
export function onCooldown(cooldowns: ReadonlyMap<string, CooldownState>, skillId: string, serverNowMs: number): boolean {
  if (serverNowMs <= 0) return false;
  const cd = cooldowns.get(skillId);
  return cd !== undefined && cd.readyAtUnixMs > serverNowMs;
}
