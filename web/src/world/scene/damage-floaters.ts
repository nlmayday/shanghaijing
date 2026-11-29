// 伤害数字的模型（P1-C11）：纯函数。数值只取服务端 DamageDealt 的结算结果，客户端不计算；
// 飘动方向只用本地表现随机（调用方注入随机源），不读任何服务端随机数。
import config from "../render-config.json";

export type FloaterKind = "hit" | "crit" | "dot" | "taken" | "shield";

export interface DamageFact {
  readonly targetId: bigint;
  readonly critical: boolean;
  /** 配置 damage_type 原值（DIRECT、PERSISTENT 等）。 */
  readonly damageType: string;
  readonly shieldAbsorbed: bigint;
  readonly hpDamage: bigint;
}

export interface FloaterSpec {
  readonly kind: FloaterKind;
  readonly text: string;
}

export interface FloaterPose {
  readonly dx: number;
  readonly dy: number;
  readonly alpha: number;
  readonly scale: number;
}

const cfg = config.damageNumbers;
const PERSISTENT = "PERSISTENT";
/** 不透明停留的前段比例，之后渐隐。 */
const FADE_START = 0.6;
/** 暴击放大回落用掉的前段比例。 */
const POP_SPAN = 0.25;
const HALF = 2;

function hpKind(fact: DamageFact, selfId: bigint | null): FloaterKind {
  if (fact.critical) return "crit";
  if (selfId !== null && fact.targetId === selfId) return "taken";
  return fact.damageType === PERSISTENT ? "dot" : "hit";
}

/** 一次结算最多两个数字：护盾吸收的，和生命伤害的。文字附加符号（括号、感叹号）是颜色之外的第二标识。 */
export function floatersOf(fact: DamageFact, selfId: bigint | null): readonly FloaterSpec[] {
  const out: FloaterSpec[] = [];
  if (fact.shieldAbsorbed > 0n) out.push({ kind: "shield", text: `(${fact.shieldAbsorbed.toString()})` });
  if (fact.hpDamage > 0n) {
    const kind = hpKind(fact, selfId);
    out.push({ kind, text: kind === "crit" ? `${fact.hpDamage.toString()}!` : fact.hpDamage.toString() });
  }
  return out;
}

/** 横向漂移像素，范围 [-driftPx, driftPx)；方向由调用方给的本地随机源决定。 */
export function driftOf(rand: () => number, driftPx: number): number {
  return (rand() * HALF - 1) * driftPx;
}

/** 出现后 ageMs 毫秒时的位置偏移、透明度与缩放；超过存活时长返回 null。 */
export function floaterPose(kind: FloaterKind, ageMs: number, driftPx: number): FloaterPose | null {
  if (ageMs >= cfg.lifetimeMs) return null;
  const t = Math.max(0, ageMs) / cfg.lifetimeMs;
  const eased = 1 - (1 - t) * (1 - t);
  const alpha = t < FADE_START ? 1 : 1 - (t - FADE_START) / (1 - FADE_START);
  const scale = kind === "crit" ? 1 + (cfg.critPopScale - 1) * (1 - Math.min(1, t / POP_SPAN)) : 1;
  return { dx: driftPx * t, dy: -cfg.risePx * eased, alpha, scale };
}
