// 序列帧图集的帧表（docs/architecture/assets.md §4）：一行一个方向、一列一帧、各动作按列连续排。
// 读出格子、锚点、显示比例、动作列与时长，换成与 Flare 精灵相同的播放帧表（SpriteFile），由同一套代码取帧。纯数据，不碰 PixiJS。
import type { FrameRect, LoopType, SpriteAction, SpriteFile } from "./flare-sprite";

const DIRECTION_NAMES = ["S", "SW", "W", "NW", "N", "NE", "E", "SE"] as const;
type DirectionName = (typeof DIRECTION_NAMES)[number];
/** 播放帧表的方向行（左 0、左上 1、上 2、右上 3、右 4、右下 5、下 6、左下 7，见 directionRow）对应的屏幕方向。 */
const PLAY_ROW_DIRECTIONS: readonly DirectionName[] = ["W", "NW", "N", "NE", "E", "SE", "S", "SW"];

export interface AtlasAction {
  readonly first: number;
  readonly frames: number;
  readonly ms: number;
  readonly loop: boolean;
  readonly hitFrame?: number;
  /** 一个循环在地上走过的距离（米），走路、跑步对齐不滑步用。 */
  readonly strideM?: number;
}

export interface AtlasTable {
  readonly image: string;
  readonly cell: readonly [number, number];
  readonly anchor: readonly [number, number];
  readonly scale: number;
  readonly directions: readonly DirectionName[];
  readonly actions: Readonly<Record<string, AtlasAction>>;
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);
const isPositive = (v: unknown): v is number => typeof v === "number" && Number.isFinite(v) && v > 0;
const isCount = (v: unknown, min: number): v is number => typeof v === "number" && Number.isInteger(v) && v >= min;
/** 图片只认同目录下的文件名（可带内容哈希），不认路径。 */
const IMAGE_NAME = /^(?!.*\.\.)[A-Za-z0-9_.-]+$/u;

/** 是不是序列帧图集帧表（Flare 帧表没有 cell 与 directions）。 */
export function isAtlasTable(raw: unknown): boolean {
  return isRecord(raw) && Array.isArray(raw["cell"]) && Array.isArray(raw["directions"]);
}

function pair(raw: unknown, name: string, ok: (v: unknown) => boolean): readonly [number, number] {
  if (!Array.isArray(raw) || raw.length !== 2 || !raw.every(ok)) throw new Error(`atlas ${name} must be two numbers`);
  return [raw[0] as number, raw[1] as number];
}

function parseAction(name: string, raw: unknown): AtlasAction {
  if (!isRecord(raw)) throw new Error(`atlas action ${name} is not an object`);
  const { first, frames, ms, loop } = raw;
  if (!isCount(first, 0) || !isCount(frames, 1) || !isPositive(ms) || typeof loop !== "boolean") throw new Error(`atlas action ${name} needs first, frames, ms, loop`);
  const hit = raw["hit_frame"];
  if (hit !== undefined && !(isCount(hit, 0) && hit < frames)) throw new Error(`atlas action ${name} has bad hit_frame`);
  const stride = raw["stride_m"];
  if (stride !== undefined && !isPositive(stride)) throw new Error(`atlas action ${name} has bad stride_m`);
  return { first, frames, ms, loop, ...(hit === undefined ? {} : { hitFrame: hit }), ...(stride === undefined ? {} : { strideM: stride }) };
}

/** 校验并解析帧表；不合格整份拒绝（资源层降级为占位）。 */
export function parseAtlasTable(raw: unknown): AtlasTable {
  if (!isRecord(raw)) throw new Error("atlas table is not an object");
  const image = raw["image"];
  if (typeof image !== "string" || !IMAGE_NAME.test(image)) throw new Error("atlas image must be a file name");
  const dirs = raw["directions"];
  if (!Array.isArray(dirs) || dirs.length !== 8 || !DIRECTION_NAMES.every((d) => dirs.includes(d))) throw new Error("atlas directions must list S SW W NW N NE E SE once each");
  const scale = raw["scale"] ?? 1;
  if (!isPositive(scale)) throw new Error("atlas scale must be positive");
  if (!isRecord(raw["actions"])) throw new Error("atlas actions missing");
  const actions = Object.fromEntries(Object.entries(raw["actions"]).map(([n, a]) => [n, parseAction(n, a)]));
  if (actions["idle"] === undefined) throw new Error("atlas needs an idle action");
  return { image, cell: pair(raw["cell"], "cell", isPositive), anchor: pair(raw["anchor"], "anchor", (v) => typeof v === "number"), scale, directions: dirs as DirectionName[], actions };
}

export interface AtlasPlayOptions {
  /** 移动速度（毫米/秒）；给了且跑动动作有 stride_m 时，跑动周期按步距算。 */
  readonly moveSpeedMmPerS?: number;
  /** 覆盖帧表里的步距（米），开发预览调参用。 */
  readonly strideM?: number;
}

/** 播放动作名 ← 帧表动作名（缺的不生成，播放时按 fx-config 的回退链退到站立）。施法回退到挥砍，所以 attack 同时用于普攻与施法。 */
const PLAY_ACTIONS: readonly (readonly [string, readonly string[]])[] = [
  ["stance", ["idle"]],
  ["run", ["run", "walk"]],
  ["swing", ["attack"]],
  ["hit", ["hit"]],
  ["die", ["death"]],
];

function cycleMs(a: AtlasAction, opts: AtlasPlayOptions): number {
  const stride = opts.strideM ?? a.strideM;
  if (stride === undefined || opts.moveSpeedMmPerS === undefined || opts.moveSpeedMmPerS <= 0) return a.ms;
  return Math.round((stride * 1_000_000) / opts.moveSpeedMmPerS);
}

/** 招式专用动作（如九尾狐王的 attack_phantom、attack_field）：按原名生成，由 fx-config 的 skillActions 指给技能。 */
const MOVE_PREFIX = "attack_";

export function atlasToSpriteFile(t: AtlasTable, opts: AtlasPlayOptions = {}): { readonly file: SpriteFile; readonly scale: number } {
  const [w, h] = t.cell;
  const [ax, ay] = t.anchor;
  const sheetRows = PLAY_ROW_DIRECTIONS.map((d) => t.directions.indexOf(d));
  const column = (col: number): readonly FrameRect[] => sheetRows.map((r) => [col * w, r * h, w, h, ax, ay] as const);
  const actions: Record<string, SpriteAction> = {};
  const moves = Object.keys(t.actions).filter((n) => n.startsWith(MOVE_PREFIX)).map((n): readonly [string, readonly string[]] => [n, [n]]);
  for (const [play, sources] of [...PLAY_ACTIONS, ...moves]) {
    const src = sources.map((n) => t.actions[n]).find((a) => a !== undefined);
    if (src === undefined) continue;
    const loop: LoopType = src.loop ? "looped" : "play_once";
    const frames = Array.from({ length: src.frames }, (_, i) => column(src.first + i));
    const durationMs = play === "run" ? cycleMs(src, opts) : src.ms;
    const stride = play === "run" ? (opts.strideM ?? src.strideM) : undefined;
    actions[play] = { image: 0, durationMs, loop, frames, ...(src.hitFrame === undefined ? {} : { hitFrame: src.hitFrame }), ...(stride === undefined ? {} : { strideM: stride }) };
  }
  return { file: { images: [t.image], actions }, scale: t.scale };
}
