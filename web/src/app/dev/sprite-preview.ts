// 精灵验收页（#/dev/sprites?id=<资源 ID>，P2-C21）的纯函数：一个精灵 8 个方向 × 待机、走路、攻击、受击、死亡。
// 取帧走世界里同一套代码（actor.ts、action-timeline.ts），攻击按出招进度循环，帧表有 hit_frame 时同样对齐。
import { isResourceId, type ResourceId } from "../../assets/manifest";
import { screenToWorld, worldToScreen } from "../../world/projection";
import type { ActionFrame } from "../../world/scene/action-timeline";

/** 帧表的方向顺序（docs/architecture/assets.md §4），屏幕坐标 y 向下。 */
export const PREVIEW_DIRECTIONS: readonly { readonly name: string; readonly dir: { readonly x: number; readonly y: number } }[] = [
  { name: "S", dir: { x: 0, y: 1 } },
  { name: "SW", dir: { x: -1, y: 1 } },
  { name: "W", dir: { x: -1, y: 0 } },
  { name: "NW", dir: { x: -1, y: -1 } },
  { name: "N", dir: { x: 0, y: -1 } },
  { name: "NE", dir: { x: 1, y: -1 } },
  { name: "E", dir: { x: 1, y: 0 } },
  { name: "SE", dir: { x: 1, y: 1 } },
];

export type PreviewRow = "idle" | "walk" | "attack" | "hit" | "death";
export const PREVIEW_ROWS: readonly PreviewRow[] = ["idle", "walk", "attack", "hit", "death"];

/** 攻击演示一轮的时长（毫秒）。 */
export const ATTACK_LOOP_MS = 1200;
/** 受击演示一轮的时长（毫秒）：播完两帧后停一会再重来，便于看清。 */
export const HIT_LOOP_MS = 800;
/** 死亡演示一轮的时长（毫秒）：播完后停在最后一帧（躺地），再从头来。 */
export const DEATH_LOOP_MS = 2400;
const DEFAULT_IDS = ["MON_M101_DEFAULT_SPRITE_V001", "MON_M102_DEFAULT_SPRITE_V001", "MON_M104_DEFAULT_SPRITE_V001"];

export function previewIdsFrom(hash: string): readonly ResourceId[] {
  const raw = new URLSearchParams(hash.split("?")[1] ?? "").get("id");
  const ids = (raw === null ? DEFAULT_IDS : raw.split(",")).map((s) => s.trim());
  return ids.filter(isResourceId);
}

/** 调步距模式（&stride=<米>、&speed=<毫米/秒>、&mincycle=<毫秒>）：走路行的精灵按移速移动，周期按步距 ÷ 移速（不短于周期下限），目测脚是否打滑、换脚是否太快。 */
export interface PreviewTuning {
  readonly strideM: number | null;
  readonly speedMmPerS: number;
  /** 覆盖跑动周期下限；null 用 render-config runCycleMinMs。 */
  readonly minCycleMs: number | null;
}

/** 怪物移速默认值（monster_templates 的 move_speed_mm_s，狐灵、山魈都是 3000）。 */
const DEFAULT_TUNING_SPEED = 3000;

function positive(raw: string | null): number | null {
  const v = raw === null ? Number.NaN : Number(raw);
  return Number.isFinite(v) && v > 0 ? v : null;
}

export function previewTuningFrom(hash: string): PreviewTuning | null {
  const q = new URLSearchParams(hash.split("?")[1] ?? "");
  if (!q.has("stride") && !q.has("speed") && !q.has("mincycle")) return null;
  return { strideM: positive(q.get("stride")), speedMmPerS: positive(q.get("speed")) ?? DEFAULT_TUNING_SPEED, minCycleMs: positive(q.get("mincycle")) };
}

/** 走路的精灵此刻相对格子中心的位移（基准像素）：沿屏幕朝向按移速走，超出 spanPx 回绕。 */
export function walkOffsetPx(dir: { readonly x: number; readonly y: number }, speedMmPerS: number, tMs: number, spanPx: number): { dx: number; dy: number } {
  const w = screenToWorld(dir.x, dir.y);
  const len = Math.hypot(w.x, w.y);
  const metres = (speedMmPerS * tMs) / 1_000_000;
  const s = worldToScreen({ x: (w.x / len) * metres, y: (w.y / len) * metres });
  const along = Math.hypot(s.sx, s.sy);
  if (along === 0) return { dx: 0, dy: 0 };
  const wrapped = ((((along + spanPx / 2) % spanPx) + spanPx) % spanPx) - spanPx / 2;
  return { dx: (s.sx / along) * wrapped, dy: (s.sy / along) * wrapped };
}

/** &dir= 给的方向（逗号分隔、大小写不论），按帧表顺序；没给或都不认得时全部 8 个。 */
export function previewDirsFrom(hash: string): typeof PREVIEW_DIRECTIONS {
  const raw = new URLSearchParams(hash.split("?")[1] ?? "").get("dir");
  const want = new Set((raw ?? "").split(",").map((v) => v.trim().toUpperCase()));
  const picked = PREVIEW_DIRECTIONS.filter((d) => want.has(d.name));
  return picked.length === 0 ? PREVIEW_DIRECTIONS : picked;
}

export function previewFrame(row: PreviewRow, tMs: number, tuning?: PreviewTuning | null): ActionFrame {
  if (row === "walk" && tuning != null) {
    return { action: "run", mode: "clock", progress: 0, elapsedMs: tMs, speedMmPerS: tuning.speedMmPerS, ...(tuning.strideM === null ? {} : { strideM: tuning.strideM }), ...(tuning.minCycleMs === null ? {} : { minCycleMs: tuning.minCycleMs }) };
  }
  if (row === "hit") return { action: "hit", mode: "clock", progress: 0, elapsedMs: tMs % HIT_LOOP_MS };
  if (row === "death") return { action: "die", mode: "clock", progress: 0, elapsedMs: tMs % DEATH_LOOP_MS };
  if (row === "attack") return { action: "swing", mode: "progress", progress: (tMs % ATTACK_LOOP_MS) / ATTACK_LOOP_MS, elapsedMs: tMs % ATTACK_LOOP_MS };
  return { action: row === "walk" ? "run" : "stance", mode: "clock", progress: 0, elapsedMs: tMs };
}
