// 滚轮拉近（总指挥 2026-12-27 裁定，PC MMO 通行操作）：只能拉近，不能比场景配置的视野更远（视野是 PVP 公平项，
// PC 视野已单独定过）。档位与一格滚轮的大小在 render-config 的 userZoom；档位存本地设置，换图保留。
// 镜头系数 = 场景系数（camera-zoom.ts）× 拉近系数，过渡与场景切换共用同一个平滑控制器。
import config from "./render-config.json";

const LEVELS: readonly number[] = config.userZoom.levels;
const TOP = LEVELS.length - 1;

/** 本地设置里存档位序号的键。 */
export const USER_ZOOM_KEY = "shj.settings.camera_zoom_level";

const clampLevel = (i: number): number => Math.min(TOP, Math.max(0, Math.trunc(i)));

/** 一档滚动后的档位：direction < 0 拉近，> 0 退回；两头夹住。 */
export function stepZoomLevel(level: number, direction: number, count: number = LEVELS.length): number {
  const next = direction < 0 ? level + 1 : direction > 0 ? level - 1 : level;
  return Math.min(count - 1, Math.max(0, next));
}

/** 档位对应的拉近系数（不小于 1）。 */
export const userZoomFactor = (level: number): number => LEVELS[clampLevel(level)] ?? 1;

/** 实际镜头系数：拉近系数按不小于 1 算，所以永远不比场景视野更远。 */
export const combinedZoom = (sceneZoom: number, factor: number): number => sceneZoom * Math.max(1, factor);

/**
 * 滚轮累积：返回这一下要换几档的方向（-1 拉近、1 退回、0 不换）。一格鼠标滚轮直接换一档，
 * 触控板的小步累积够 stepDelta 才换；反向滚动清掉没用完的累积。
 */
export function createWheelStepper(stepDelta: number): (deltaY: number) => number {
  let acc = 0;
  return (deltaY) => {
    if (deltaY === 0) return 0;
    if (Math.sign(deltaY) !== Math.sign(acc)) acc = 0;
    acc += deltaY;
    if (Math.abs(acc) < stepDelta) return 0;
    acc = 0;
    return Math.sign(deltaY);
  };
}

/** 读本地设置里的档位；没存过、坏值、存储不可用按第 0 档，越界夹回。 */
export function readUserZoomLevel(storage: Pick<Storage, "getItem"> | null): number {
  try {
    const raw = storage?.getItem(USER_ZOOM_KEY) ?? null;
    const n = raw === null ? 0 : Number(raw);
    return Number.isFinite(n) ? clampLevel(n) : 0;
  } catch {
    return 0;
  }
}

/** 写本地设置；存储不可用（隐私模式等）时什么也不做。 */
export function writeUserZoomLevel(storage: Pick<Storage, "setItem"> | null, level: number): void {
  try {
    storage?.setItem(USER_ZOOM_KEY, String(clampLevel(level)));
  } catch {
    // 存不了只是下次进图回到第 0 档，不影响游戏。
  }
}
