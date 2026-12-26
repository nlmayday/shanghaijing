// 伤害数字的模型（P1-C11）：纯函数。数值只取服务端 DamageDealt 的结算结果，客户端不计算；
// 飘动方向只用本地表现随机（调用方注入随机源），不读任何服务端随机数。
import config from "../render-config.json";
import { ControlResistReason } from "../../gen/shj/v1/world_combat_pb";

export type FloaterKind = "hit" | "crit" | "dot" | "taken" | "shield" | "heal" | "resist";

export interface DamageFact {
  readonly targetId: bigint;
  readonly critical: boolean;
  /** 配置 damage_type 原值（DIRECT、PERSISTENT 等）。 */
  readonly damageType: string;
  readonly shieldAbsorbed: bigint;
  readonly hpDamage: bigint;
}

/** 一次治疗结算（HealDone）：amount 是服务端算好的实际回复量，溢出部分不显示。 */
export interface HealFact {
  readonly targetId: bigint;
  readonly amount: bigint;
  readonly critical: boolean;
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
/** 暴击回弹的半周期数（cos 走过 2.5 个半周期：先回落、过冲变小、再回到 1）。 */
const CRIT_BOUNCE_TURNS = 2.5;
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

/** 治疗数字：“+”号是颜色之外的第二标识；暴击加感叹号；实际回复为 0（全部溢出）不出数字。 */
export function healFloatersOf(fact: HealFact): readonly FloaterSpec[] {
  if (fact.amount <= 0n) return [];
  return [{ kind: "heal", text: `+${fact.amount.toString()}${fact.critical ? "!" : ""}` }];
}

/** 出字的抵抗原因与文案键：霸体挡控出“免控”（E01 裁定⑤），递减免疫、击退窗口出“免疫”（总指挥 2026-12-26 验收裁定）。 */
const RESIST_KEYS: ReadonlyMap<ControlResistReason, string> = new Map([
  [ControlResistReason.SUPER_ARMOR, "loc.ui.world.resist.super_armor"],
  [ControlResistReason.DR_IMMUNE, "loc.ui.world.resist.immune"],
  [ControlResistReason.KNOCKBACK_WINDOW, "loc.ui.world.resist.immune"],
]);

/** 控制被抵抗（服务端 ControlResisted，P2-S07j）：按原因出一个文字飘字；文案走文案表。 */
export function resistFloatersOf(reason: ControlResistReason, copy: (key: string) => string): readonly FloaterSpec[] {
  const key = RESIST_KEYS.get(reason);
  return key === undefined ? [] : [{ kind: "resist", text: copy(key) }];
}

/** 数字与符号约 0.6 个字号宽，中文等全角字按 1 个字号宽（错行避让估算宽度用）。 */
const NARROW_GLYPH_EM = 0.6;
const ASCII_MAX = 0x7f;
export function textWidthEm(text: string): number {
  let em = 0;
  for (const ch of text) em += (ch.codePointAt(0) ?? 0) > ASCII_MAX ? 1 : NARROW_GLYPH_EM;
  return em;
}

/** 斜飘方向（总指挥 2026-12-26 伤害数字二改）：往远离参照点的一侧，1 右、-1 左；重合时取右。 */
export function floatSide(targetSx: number, refSx: number): 1 | -1 {
  return targetSx >= refSx ? 1 : -1;
}

/** 各类数字的字号：暴击大一档，自己受到的小一档。 */
export function fontPxOf(kind: FloaterKind): number {
  if (kind === "crit") return cfg.critFontPx;
  if (kind === "resist") return cfg.resistFontPx;
  return kind === "taken" ? cfg.takenFontPx : cfg.fontPx;
}

/** 起跳点：目标胸口（脚底往上 chestFraction 个身高，世界像素，y 向下）。 */
export function chestY(footSy: number, bodyPx: number): number {
  return footSy - bodyPx * cfg.chestFraction;
}

/** 屏幕上一个数字占的框：x 是中心，y 是底边（文本锚点 0.5, 1）。 */
export interface FloaterBox {
  readonly x: number;
  readonly y: number;
  readonly w: number;
  readonly h: number;
}

const overlaps = (a: FloaterBox, b: FloaterBox): boolean => Math.abs(a.x - b.x) < (a.w + b.w) / HALF && Math.abs(a.y - b.y) < (a.h + b.h) / HALF;

/** 新数字的起跳行：从 base（胸口）那一行起往下，第一行与 live（这只目标仍在飘的数字此刻的框）都不相交的；都占满回到 0。 */
export function freeRow(base: { readonly x: number; readonly y: number }, w: number, h: number, live: readonly FloaterBox[], uiScale = 1): number {
  for (let r = 0; r < cfg.rows; r += 1) {
    const box = { x: base.x, y: base.y + r * cfg.rowStepPx * uiScale, w, h };
    if (!live.some((l) => overlaps(box, l))) return r;
  }
  return 0;
}

/** 横向漂移像素，范围 [-driftPx, driftPx)；方向由调用方给的本地随机源决定。 */
export function driftOf(rand: () => number, driftPx: number): number {
  return (rand() * HALF - 1) * driftPx;
}

/** 弹出缩放：普通数字快速从 hitPopScale 回到 1；暴击从 critPopScale 带一次过冲回弹到 1。 */
function popScale(kind: FloaterKind, ageMs: number): number {
  const age = Math.max(0, ageMs);
  if (kind === "crit") {
    if (age >= cfg.critPopMs) return 1;
    const u = age / cfg.critPopMs;
    return 1 + (cfg.critPopScale - 1) * (1 - u) * (1 - u) * Math.cos(u * CRIT_BOUNCE_TURNS * Math.PI);
  }
  if (age >= cfg.popMs) return 1;
  const u = age / cfg.popMs;
  return 1 + (cfg.hitPopScale - 1) * (1 - u) * (1 - u);
}

/**
 * 出现后 ageMs 毫秒时的位置偏移、透明度与缩放；超过存活时长返回 null。
 * uiScale 是界面系数（世界缩放的倒数）：偏移与缩放都乘它，数字在屏幕上大小固定。
 */
export function floaterPose(kind: FloaterKind, ageMs: number, driftPx: number, uiScale = 1): FloaterPose | null {
  if (ageMs >= cfg.lifetimeMs) return null;
  const t = Math.max(0, ageMs) / cfg.lifetimeMs;
  const eased = 1 - (1 - t) * (1 - t);
  const alpha = t < FADE_START ? 1 : 1 - (t - FADE_START) / (1 - FADE_START);
  return { dx: driftPx * t * uiScale, dy: -cfg.risePx * eased * uiScale, alpha, scale: popScale(kind, ageMs) * uiScale };
}
