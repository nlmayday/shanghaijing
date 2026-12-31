// 每个实体的动作与受击状态（P1 v0.1），不碰 PixiJS：出招时刻、受击、死亡，按动作时间线给出此刻的帧，
// 以及受击闪白、抖动、推开与后仰的表现偏移。状态只来自服务端事件与状态层的生死，客户端不判定。
import { hitReactPose, type HitStrength } from "../fx/anim";
import type { CastFact } from "../fx/cues";
import { knockbackPose, type HitFeel } from "../fx/hit-feel";
import { actionAt, castStyleOf, castVariantOf, castTiming, type ActionFrame, type CastTiming } from "./action-timeline";
import fxConfig from "../fx/fx-config.json";

/** 进入视野时已死：当作很久以前死的，死亡动作直接停在最后一帧。 */
const LONG_DEAD_MS = 1_000_000;

export interface ScreenDir {
  readonly x: number;
  readonly y: number;
}

export interface ReactOffset {
  readonly white: number;
  readonly dx: number;
  readonly dy: number;
  readonly tilt: number;
}

interface HitRecord {
  readonly bornMs: number;
  readonly strength: HitStrength;
  readonly feel: HitFeel;
  readonly dir: ScreenDir;
  /** 这一下闪不闪白：距上次闪白不足 whiteMinGapMs 的不闪（多段伤害不连闪）。 */
  readonly white: boolean;
}

interface Anim {
  cast: CastTiming | null;
  castTarget: bigint;
  hitAtMs: number | null;
  diedAtMs: number | null;
  alive: boolean | null;
  react: HitRecord | null;
  /** 出手闪的开始时刻；没有为 null。 */
  flashAtMs: number | null;
  /** 当前出招是玩家的（只有玩家前倾）。 */
  castByPlayer: boolean;
  /** 上次受击闪白的时刻；没闪过为 null。 */
  lastWhiteMs: number | null;
}

export interface UnitAnims {
  /** toLocal：服务端 Unix 毫秒 → 本地时刻（P1-S07 绝对时刻用）；不给时按收到时刻推算。 */
  cast(fact: Extract<CastFact, { kind: "start" }>, nowMs: number, isPlayer: boolean, toLocal?: (unixMs: number) => number): void;
  cancel(casterId: bigint): void;
  hit(targetId: bigint, strength: HitStrength, feel: HitFeel, dir: ScreenDir, nowMs: number): void;
  /** 出手前倾的程度（0 到 1）：玩家起手到提交升到 1（手感裁定⑨）；怪物前摇不倾、提交那一刻到 1（E01 裁定②）；提交后 leanBackMs 内回到 0。 */
  leanOf(id: bigint, nowMs: number): number;
  /** 怪物蓄力程度（0 到 1，E01 裁定②）：前摇期间随进度升到 1，提交后为 0；玩家恒为 0。 */
  chargeOf(id: bigint, nowMs: number): number;
  /** 出手闪（手感裁定⑧）：不画地面红圈的小怪普攻出手时只闪白，不抖不推。 */
  flash(id: bigint, nowMs: number): void;
  /** 每帧报告生死：活转死记死亡时刻，死转活清掉。 */
  life(id: bigint, alive: boolean, nowMs: number): void;
  frameOf(id: bigint, nowMs: number, moving: boolean): ActionFrame;
  /** 出招中（起手到收招）时的目标，用来朝向目标。 */
  castTargetOf(id: bigint, nowMs: number): bigint | null;
  reactOf(id: bigint, nowMs: number): ReactOffset | null;
  forget(id: bigint): void;
}

const fresh = (): Anim => ({ cast: null, castTarget: 0n, hitAtMs: null, diedAtMs: null, alive: null, react: null, flashAtMs: null, castByPlayer: false, lastWhiteMs: null });

/** 出手闪此刻的白度：castFlashMs 内由峰值线性退到 0；结束返回 null。 */
function castFlashWhite(a: Anim, nowMs: number): number | null {
  if (a.flashAtMs === null) return null;
  const t = nowMs - a.flashAtMs;
  if (t >= fxConfig.hitReact.castFlashMs) {
    a.flashAtMs = null;
    return null;
  }
  return fxConfig.hitReact.castFlashPeak * (1 - Math.max(0, t) / fxConfig.hitReact.castFlashMs);
}

export function createUnitAnims(): UnitAnims {
  const anims = new Map<bigint, Anim>();
  const of = (id: bigint): Anim => {
    const have = anims.get(id);
    if (have) return have;
    const made = fresh();
    anims.set(id, made);
    return made;
  };
  return {
    cast(fact, nowMs, isPlayer, toLocal) {
      const a = of(fact.casterId);
      const timing = castTiming(fact, nowMs, castStyleOf(fact.skillId, isPlayer), toLocal);
      const variant = castVariantOf(fact.skillId, fact.anim);
      a.cast = variant === undefined ? timing : { ...timing, variant };
      a.castByPlayer = isPlayer;
      a.castTarget = fact.targetId;
    },
    cancel(casterId) {
      const a = anims.get(casterId);
      if (a) a.cast = null;
    },
    hit(targetId, strength, feel, dir, nowMs) {
      const a = of(targetId);
      a.hitAtMs = nowMs;
      const white = a.lastWhiteMs === null || nowMs - a.lastWhiteMs >= fxConfig.hitReact.whiteMinGapMs;
      if (white) a.lastWhiteMs = nowMs;
      a.react = { bornMs: nowMs, strength, feel, dir, white };
    },
    leanOf(id, nowMs) {
      const c = anims.get(id);
      const cast = c?.cast;
      if (!c || !cast || nowMs < cast.startMs) return 0;
      if (nowMs < cast.commitMs && !c.castByPlayer) return 0;
      if (nowMs <= cast.commitMs) return cast.commitMs > cast.startMs ? (nowMs - cast.startMs) / (cast.commitMs - cast.startMs) : 1;
      const back = (nowMs - cast.commitMs) / fxConfig.actions.leanBackMs;
      return back >= 1 ? 0 : 1 - back;
    },
    chargeOf(id, nowMs) {
      const c = anims.get(id);
      const cast = c?.cast;
      if (!c || c.castByPlayer || !cast || nowMs < cast.startMs || nowMs > cast.commitMs || cast.commitMs <= cast.startMs) return 0;
      return (nowMs - cast.startMs) / (cast.commitMs - cast.startMs);
    },
    flash(id, nowMs) {
      of(id).flashAtMs = nowMs;
    },
    life(id, alive, nowMs) {
      const a = of(id);
      if (alive) a.diedAtMs = null;
      else if (a.diedAtMs === null) a.diedAtMs = a.alive === true ? nowMs : nowMs - LONG_DEAD_MS;
      a.alive = alive;
    },
    frameOf(id, nowMs, moving) {
      const a = anims.get(id);
      const f = actionAt(a ?? fresh(), nowMs, moving);
      // 被移动打断的出招就此作废，停下来也不再接着播。
      if (a?.cast && moving && f.action === "run" && nowMs < a.cast.endMs) a.cast = null;
      return f;
    },
    castTargetOf(id, nowMs) {
      const a = anims.get(id);
      if (!a?.cast || a.castTarget === 0n || nowMs < a.cast.startMs || nowMs >= a.cast.endMs) return null;
      return a.castTarget;
    },
    reactOf(id, nowMs) {
      const a = anims.get(id);
      const h = a?.react;
      if (!a) return null;
      if (!h) {
        const w = castFlashWhite(a, nowMs);
        return w === null ? null : { white: w, dx: 0, dy: 0, tilt: 0 };
      }
      const elapsed = nowMs - h.bornMs;
      const flash = hitReactPose(elapsed, h.strength);
      const knock = knockbackPose(elapsed, h.feel);
      if (flash === null && knock === null) {
        a.react = null;
        return null;
      }
      const push = knock?.push ?? 0;
      const lean = h.dir.x >= 0 ? 1 : -1;
      return { white: h.white ? (flash?.white ?? 0) : 0, dx: (flash?.dxPx ?? 0) + h.dir.x * push, dy: h.dir.y * push, tilt: lean * (knock?.tilt ?? 0) };
    },
    forget(id) {
      anims.delete(id);
    },
  };
}
