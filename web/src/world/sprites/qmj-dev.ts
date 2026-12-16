// 开发预览：青冥男弟子八方向待机与行走/跑步序列帧（DEC-173 动画试点，开发构建与开发机部署里 #/world?sprite=qmj 打开，&sheet=3d 换 3D 渲染图集）。
// 图集是美术线的工作稿，不进素材包、不进 git：本机放在 web/public/packs/_wip/qmj/（packs/ 整个被忽略）。
// 两张图集布局相同：2688×1536，格 224×192，脚底锚点 (112,164)；8 行从上到下 S、SW、W、NW、N、NE、E、SE；每行列 0–3 待机、4–11 行走（Codex）或跑步（3D）。
import { Assets, Rectangle, Texture } from "pixi.js";
import type { AssetLoader, AssetResult } from "../../assets/loader";
import { rid, type ManifestEntry, type ResourceId } from "../../assets/manifest";
import type { FrameRect, SpriteFile } from "./flare-sprite";
import type { LoadedSprite } from "./sprite-loader";

export const QMJ_DEV_ID: ResourceId = rid("CHR_QMJ_LOCOMOTION_SPRITE_V001");
export type QmjSheet = "codex" | "3d";
// 工作稿不在资源清单里（不进素材包），开发预览直接按本机路径取。
const SHEET_URLS: Readonly<Record<QmjSheet, string>> = {
  // eslint-disable-next-line shj/no-asset-path -- 开发构建专用的美术工作稿，正式构建里 __SHJ_DEV_PAGES__ 为假，这段不会执行
  codex: "packs/_wip/qmj/CHR_QMJ_LOCOMOTION_SPRITE_V001.png",
  // eslint-disable-next-line shj/no-asset-path -- 同上（3D 渲染跑步图集，总指挥 2026-12-16）
  "3d": "packs/_wip/qmj/CHR_QMJ_3D_LOCOMOTION_SPRITE_V001.png",
};
const CELL = { w: 224, h: 192 } as const;
const ANCHOR = { x: 112, y: 164 } as const;
const IDLE_COLS = [0, 1, 2, 3] as const;
const WALK_COLS = [4, 5, 6, 7, 8, 9, 10, 11] as const;
/** 待机一轮的时长（小幅起伏，慢）。 */
const IDLE_CYCLE_MS = 1200;
/** 源图约 132 像素高，按 0.5 显示（总指挥 2026-12-16）。 */
export const QMJ_SCALE = 0.5;
/** 一个动作周期（两步）在地上走过的距离（米），对齐不滑步用；可用 &stride= 调。Codex 是行走，3D 是跑步（5 米/秒约 600 毫秒一轮）。 */
const STRIDE_M: Readonly<Record<QmjSheet, number>> = { codex: 1.3, "3d": 3.0 };

/** Flare 方向行（左 0、左上 1、上 2、右上 3、右 4、右下 5、下 6、左下 7）对应的图集行。 */
const SHEET_ROW_OF_FLARE_ROW: readonly number[] = [2, 3, 4, 5, 6, 7, 0, 1];

const rectsFor = (col: number): readonly FrameRect[] => SHEET_ROW_OF_FLARE_ROW.map((r) => [col * CELL.w, r * CELL.h, CELL.w, CELL.h, ANCHOR.x, ANCHOR.y] as const);

export function qmjSpriteFile(walkCycleMs: number): SpriteFile {
  return {
    images: ["sheet"],
    actions: {
      stance: { image: 0, durationMs: IDLE_CYCLE_MS, loop: "looped", frames: IDLE_COLS.map(rectsFor) },
      run: { image: 0, durationMs: walkCycleMs, loop: "looped", frames: WALK_COLS.map(rectsFor) },
    },
  };
}

/** 行走周期（毫秒）：一个周期走两步共 strideM 米，按移动速度算，脚下不滑。 */
export function qmjCycleMs(moveSpeedMmPerS: number, strideM: number): number {
  return Math.round((strideM * 1_000_000) / moveSpeedMmPerS);
}

/**
 * 预览参数：#/world? 后的（本机 mock）与页面地址 ? 后的（测试机：登录、选角后进 #/world 不带参数，search 一直保留）合起来，hash 里的优先。
 */
function query(hash: string, search: string): URLSearchParams {
  const merged = new URLSearchParams(search);
  new URLSearchParams(hash.split("?")[1] ?? "").forEach((v, k) => merged.set(k, v));
  return merged;
}

export function qmjRequested(hash: string, search = ""): boolean {
  return query(hash, search).get("sprite") === "qmj";
}

/** URL 里的 &sheet=：3d 选 3D 渲染图集，其余用 Codex 图集。 */
export function qmjSheet(hash: string, search = ""): QmjSheet {
  return query(hash, search).get("sheet") === "3d" ? "3d" : "codex";
}

export function qmjSheetUrl(sheet: QmjSheet): string {
  return SHEET_URLS[sheet];
}

/** URL 里的 &stride=（米）；没给或不合法时用所选图集的默认。 */
export function qmjStrideM(hash: string, search = ""): number {
  const v = Number(query(hash, search).get("stride"));
  return Number.isFinite(v) && v > 0 ? v : STRIDE_M[qmjSheet(hash, search)];
}

const ENTRY: ManifestEntry = { id: QMJ_DEV_ID, type: "sprite", file: SHEET_URLS.codex, width: CELL.w, height: CELL.h, placeholder: false, license: "wip" };

/** 把预览图集接到精灵加载器前面：预览 ID 由 load 加载，其余照旧交给原加载器。 */
export function withDevSprite(base: AssetLoader<LoadedSprite>, load: () => Promise<LoadedSprite>): AssetLoader<LoadedSprite> {
  let result: AssetResult<LoadedSprite> = { status: "loading" };
  let pending: Promise<AssetResult<LoadedSprite>> | null = null;
  const listeners = new Set<(id: ResourceId) => void>();
  const start = (): Promise<AssetResult<LoadedSprite>> => {
    pending ??= load().then(
      (value): AssetResult<LoadedSprite> => ({ status: "ready", value, placeholder: false, entry: ENTRY }),
      (): AssetResult<LoadedSprite> => ({ status: "failed" }),
    ).then((r) => {
      result = r;
      listeners.forEach((l) => l(QMJ_DEV_ID));
      return r;
    });
    return pending;
  };
  return {
    get: (id) => (id === QMJ_DEV_ID ? start() : base.get(id)),
    peek(id) {
      if (id !== QMJ_DEV_ID) return base.peek(id);
      void start();
      return result;
    },
    subscribe(listener) {
      listeners.add(listener);
      const off = base.subscribe(listener);
      return () => {
        listeners.delete(listener);
        off();
      };
    },
  };
}

/** 加载图集并切帧（PixiJS）。 */
export async function loadQmjSprite(walkCycleMs: number, which: QmjSheet = "codex"): Promise<LoadedSprite> {
  const sheet = await Assets.load<Texture>(SHEET_URLS[which]);
  const cache = new Map<string, Texture>();
  return {
    file: qmjSpriteFile(walkCycleMs),
    sheets: [sheet],
    scale: QMJ_SCALE,
    frameTexture(_image, rect) {
      const key = `${rect[0]}:${rect[1]}`;
      let tex = cache.get(key);
      if (!tex) {
        tex = new Texture({ source: sheet.source, frame: new Rectangle(rect[0], rect[1], rect[2], rect[3]) });
        cache.set(key, tex);
      }
      return tex;
    },
  };
}
