// 地标美术进场景：图按资源 ID 懒加载，到了才建节点（精灵 + 接地阴影），之后和单位一起按脚底排序。
// 图没到、缺失或失败：不画、不报错（资源层已上报）。
import { Container, Sprite, Texture } from "pixi.js";
import type { AssetLoader } from "../../assets/loader";
import { rid } from "../../assets/manifest";
import config from "../render-config.json";
import { worldCircleRadiiPx } from "../projection";
import type { BakedMarker, BakedProp } from "../predict/bake-types";
import type { Footprint } from "../sorting";
import { anchorFraction, artFootprint, boundsToSource, loadedScale, opaqueBounds, planLandmarks, type FitLookup, type LandmarkPlan } from "./landmark-art";
import type { Palette } from "./palette";

/** 接地阴影贴图的边长（像素）：一张白色径向渐变圆，按半轴缩放成椭圆、染成底色（w01 2026-12-17：原来四圈同心椭圆边是硬的，像一圈深色地皮）。 */
const SHADOW_TEX_PX = 128;
let shadowTex: Texture | null = null;
const STOPS = config.landmarkArt.shadowStops;

/** 渐变在 d（0 中心、1 外缘）处的不透明度：按 shadowStops 分段线性插值，外缘以外为 0。 */
function stopAlpha(d: number): number {
  for (let i = 1; i < STOPS.length; i += 1) {
    const [p0 = 0, a0 = 0] = STOPS[i - 1] ?? [];
    const [p1 = 1, a1 = 0] = STOPS[i] ?? [];
    if (d <= p1) return a0 + ((a1 - a0) * (d - p0)) / Math.max(p1 - p0, 1e-9);
  }
  return 0;
}

function softShadowTexture(): Texture {
  if (shadowTex !== null) return shadowTex;
  const c = document.createElement("canvas");
  c.width = SHADOW_TEX_PX;
  c.height = SHADOW_TEX_PX;
  const ctx = c.getContext("2d");
  const r = SHADOW_TEX_PX / 2;
  if (ctx) {
    // 逐像素写白色、按到中心的距离插值不透明度（不用颜色字符串）。
    const img = ctx.createImageData(SHADOW_TEX_PX, SHADOW_TEX_PX);
    for (let y = 0; y < SHADOW_TEX_PX; y += 1) {
      for (let x = 0; x < SHADOW_TEX_PX; x += 1) {
        const k = (y * SHADOW_TEX_PX + x) * 4;
        img.data.fill(255, k, k + 3);
        img.data[k + 3] = Math.round(255 * stopAlpha(Math.hypot(x + 0.5 - r, y + 0.5 - r) / r));
      }
    }
    ctx.putImageData(img, 0, 0);
  }
  shadowTex = Texture.from(c);
  return shadowTex;
}

/** 一个已建好的地标：排序层条目要的东西。 */
export interface ArtLandmark {
  readonly id: string;
  readonly x: number;
  readonly y: number;
  readonly node: Container;
  readonly footprint: Footprint;
}

export interface LandmarkArtDeps {
  readonly markers: readonly BakedMarker[];
  /** 烘焙摆件（后端 b6a77ec8）；与地标同一排序层。 */
  readonly props?: readonly BakedProp[];
  /** 资源清单里的规格（后端 23aa4de8）；拿不到时全部退回 render-config。 */
  readonly fits?: Promise<FitLookup>;
  readonly loader: Pick<AssetLoader<HTMLImageElement>, "get">;
  readonly palette: Palette;
  readonly parent: Container;
  readonly onReady: (lm: ArtLandmark) => void;
}

/** 量精灵的不透明范围：画到画布上读 alpha；读不了（无画布环境）就按整张图。 */
function measure(img: HTMLImageElement): { minX: number; maxX: number; minY: number; maxY: number } {
  const whole = { minX: 0, maxX: img.width - 1, minY: 0, maxY: img.height - 1 };
  const canvas = document.createElement("canvas");
  canvas.width = img.width;
  canvas.height = img.height;
  const ctx = canvas.getContext("2d", { willReadFrequently: true });
  if (!ctx) return whole;
  ctx.drawImage(img, 0, 0);
  return opaqueBounds(ctx.getImageData(0, 0, img.width, img.height).data, img.width, img.height) ?? whole;
}

function buildNode(plan: LandmarkPlan, img: HTMLImageElement, palette: Palette): Container {
  const node = new Container();
  if (plan.fit.shadowRadiiM) {
    const { rx, ry } = worldCircleRadiiPx(1);
    const ax = plan.fit.shadowRadiiM[0] ?? 0;
    const ay = plan.fit.shadowRadiiM[1] ?? 0;
    // 柔和：径向渐变由中心向外淡到透明，没有硬边。
    const shadow = new Sprite(softShadowTexture());
    shadow.anchor.set(0.5);
    shadow.width = rx * ax * 2;
    shadow.height = ry * ay * 2;
    shadow.tint = palette.bg;
    shadow.alpha = plan.fit.shadowAlpha ?? config.landmarkArt.shadowAlpha;
    node.addChild(shadow);
  }
  const sprite = new Sprite(Texture.from(img));
  const a = anchorFraction(plan.fit);
  sprite.anchor.set(a.x, a.y);
  const k = loadedScale(plan.fit, img.width);
  // 镜像以锚点为轴：锚点像素仍落在脚底。
  sprite.scale.set(plan.mirror ? -k : k, k);
  node.addChild(sprite);
  return node;
}

/** 开始加载所有有图的地标；每张图到了就回调 onReady。返回取消函数（场景销毁后不再回调）。 */
export function startLandmarkArt(deps: LandmarkArtDeps): () => void {
  let live = true;
  const none: FitLookup = () => undefined;
  void (deps.fits ?? Promise.resolve(none))
    .catch(() => none)
    .then((fits) => {
      if (!live) return;
      // 同一张图只量一次（w01 摆件 444 件只用 18 张图）。
      const bounds = new Map<HTMLImageElement, ReturnType<typeof measure>>();
      const measured = (img: HTMLImageElement): ReturnType<typeof measure> => {
        const hit = bounds.get(img) ?? measure(img);
        bounds.set(img, hit);
        return hit;
      };
      for (const plan of planLandmarks(deps.markers, fits, deps.props ?? [])) {
        void deps.loader.get(rid(plan.artId)).then((r) => {
          if (!live || r.status !== "ready" || deps.parent.destroyed) return;
          const node = buildNode(plan, r.value, deps.palette);
          deps.onReady({ id: plan.entryId, x: plan.x, y: plan.y, node, footprint: artFootprint(plan, plan.fit, boundsToSource(measured(r.value), plan.fit, r.value.width)) });
        });
      }
    });
  return () => {
    live = false;
  };
}
