// Flare 占位精灵的帧表（tools/assetpack/src/sprites.ts 生成的 JSON）。纯数据与纯函数，不碰 PixiJS。
// frames[帧][方向] = [x, y, 宽, 高, 锚点x, 锚点y]，锚点是脚底在帧内的位置。

import renderConfig from "../render-config.json";

export type FrameRect = readonly [number, number, number, number, number, number];
export type LoopType = "looped" | "back_forth" | "play_once";

export interface SpriteAction {
  readonly image: number;
  readonly durationMs: number;
  readonly loop: LoopType;
  readonly frames: readonly (readonly FrameRect[])[];
  /** 命中帧（序列帧图集帧表的 hit_frame）：出招时挥出那一刻显示这一帧。Flare 帧表没有。 */
  readonly hitFrame?: number;
  /** 一个走路周期的步距（米，帧表 stride_m）：播放时按单位实际移速换周期，脚步不打滑。Flare 帧表没有。 */
  readonly strideM?: number | undefined;
}

export interface SpriteFile {
  readonly images: readonly string[];
  readonly actions: Readonly<Record<string, SpriteAction>>;
}

const LOOPS: readonly LoopType[] = ["looped", "back_forth", "play_once"];

function parseAction(name: string, raw: unknown, imageCount: number): SpriteAction {
  const a = raw as Record<string, unknown> | null;
  if (!a || typeof a !== "object") throw new Error(`action ${name} is not an object`);
  const image = a["image"];
  const durationMs = a["durationMs"];
  const loop = a["loop"] as LoopType;
  const frames = a["frames"];
  if (typeof image !== "number" || image < 0 || image >= imageCount) throw new Error(`action ${name} has bad image`);
  if (typeof durationMs !== "number" || durationMs <= 0) throw new Error(`action ${name} has bad duration`);
  if (!LOOPS.includes(loop)) throw new Error(`action ${name} has bad loop`);
  if (!Array.isArray(frames) || frames.length === 0) throw new Error(`action ${name} has no frames`);
  return { image, durationMs, loop, frames: frames as SpriteAction["frames"] };
}

export function parseSpriteFile(raw: unknown): SpriteFile {
  const r = raw as Record<string, unknown> | null;
  if (!r || typeof r !== "object") throw new Error("sprite is not an object");
  const images = r["images"];
  if (!Array.isArray(images) || images.length === 0 || !images.every((i) => typeof i === "string")) {
    throw new Error("sprite has no images");
  }
  const actionsRaw = r["actions"] as Record<string, unknown> | undefined;
  if (!actionsRaw || typeof actionsRaw !== "object") throw new Error("sprite has no actions");
  const actions = Object.fromEntries(
    Object.entries(actionsRaw).map(([name, a]) => [name, parseAction(name, a, images.length)]),
  );
  if (Object.keys(actions).length === 0) throw new Error("sprite has no actions");
  return { images: images as string[], actions };
}

/**
 * 跑动一个周期的时长：有步距且在移动时 = 步距 ÷ 移速，但不短于 minMs（runCycleFloorMs：玩家用走路帧跑得快时换脚太快像抽搐，
 * 宁可略滑）；否则用动作自己的时长。strideOverride、minMs 也给验收页目测调用。
 */
export function runCycleMs(action: SpriteAction, speedMmPerS: number, strideOverride?: number, minMs = 0): number {
  const stride = strideOverride ?? action.strideM;
  if (stride === undefined || !(speedMmPerS > 0)) return action.durationMs;
  return Math.max(minMs, Math.round((stride * 1_000_000) / speedMmPerS));
}

/** 跑动周期下限（毫秒）：只给玩家角色（render-config runCycleMinMs.player），怪物、NPC 为 0（照步距算）。 */
export function runCycleFloorMs(kind: "player" | "monster" | "dummy" | "npc"): number {
  return kind === "player" ? renderConfig.runCycleMinMs.player : 0;
}

/** 动作开始后 tMs 应显示第几帧。 */
export function frameIndex(action: SpriteAction, tMs: number): number {
  const n = action.frames.length;
  if (n <= 1) return 0;
  if (action.loop === "back_forth") {
    const steps = 2 * (n - 1);
    const step = Math.floor((tMs / action.durationMs) * steps) % steps;
    return step < n ? step : steps - step;
  }
  const raw = Math.floor((tMs / action.durationMs) * n);
  return action.loop === "play_once" ? Math.min(n - 1, raw) : raw % n;
}

/** 面向镜头（屏幕下方）的方向行。 */
export const FACING_CAMERA_ROW = 6;

/**
 * 屏幕方向（y 向下）到 Flare 帧表的方向行：左 0、左上 1、上 2、右上 3、右 4、右下 5、下 6、左下 7。
 * 推导：Flare 的 calcDirection 在它的等距地图坐标里取角度，换到屏幕后正好是这个顺序（与本项目同为 2:1 等距）。
 */
export function directionRow(screenDir: { readonly x: number; readonly y: number }): number {
  if (screenDir.x === 0 && screenDir.y === 0) return FACING_CAMERA_ROW;
  const octant = Math.round(Math.atan2(screenDir.y, screenDir.x) / (Math.PI / 4));
  return (((octant + 4) % 8) + 8) % 8;
}
