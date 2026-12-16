// 精灵验收页（#/dev/sprites?id=<资源 ID>，P2-C21）的纯函数：一个精灵 8 个方向 × 待机、走路、攻击、受击、死亡。
// 取帧走世界里同一套代码（actor.ts、action-timeline.ts），攻击按出招进度循环，帧表有 hit_frame 时同样对齐。
import { isResourceId, type ResourceId } from "../../assets/manifest";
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

export function previewFrame(row: PreviewRow, tMs: number): ActionFrame {
  if (row === "hit") return { action: "hit", mode: "clock", progress: 0, elapsedMs: tMs % HIT_LOOP_MS };
  if (row === "death") return { action: "die", mode: "clock", progress: 0, elapsedMs: tMs % DEATH_LOOP_MS };
  if (row === "attack") return { action: "swing", mode: "progress", progress: (tMs % ATTACK_LOOP_MS) / ATTACK_LOOP_MS, elapsedMs: tMs % ATTACK_LOOP_MS };
  return { action: row === "walk" ? "run" : "stance", mode: "clock", progress: 0, elapsedMs: tMs };
}
