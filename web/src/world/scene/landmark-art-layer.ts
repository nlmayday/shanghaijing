// 地标美术进场景：图按资源 ID 懒加载，到了才建节点（精灵 + 接地阴影），之后和单位一起按脚底排序。
// 图没到、缺失或失败：不画、不报错（资源层已上报）。
import { Container, Graphics, Sprite, Texture } from "pixi.js";
import type { AssetLoader } from "../../assets/loader";
import { rid } from "../../assets/manifest";
import config from "../render-config.json";
import { worldCircleRadiiPx } from "../projection";
import type { BakedMarker } from "../predict/bake-types";
import type { Footprint } from "../sorting";
import { anchorFraction, artFootprint, boundsToSource, loadedScale, opaqueBounds, planLandmarks, type LandmarkPlan } from "./landmark-art";
import type { Palette } from "./palette";

/** 接地阴影各圈相对外圈半轴的比例。 */
const SHADOW_RING_SCALES: readonly number[] = [1, 0.82, 0.64, 0.46];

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
    const shadow = new Graphics();
    // 柔和：几圈同心椭圆叠加，越靠里越深
    const rings = SHADOW_RING_SCALES;
    for (const k of rings) shadow.ellipse(0, 0, rx * ax * k, ry * ay * k).fill({ color: palette.bg, alpha: config.landmarkArt.shadowAlpha / rings.length });
    node.addChild(shadow);
  }
  const sprite = new Sprite(Texture.from(img));
  const a = anchorFraction(plan.fit);
  sprite.anchor.set(a.x, a.y);
  sprite.scale.set(loadedScale(plan.fit, img.width));
  node.addChild(sprite);
  return node;
}

/** 开始加载所有有图的地标；每张图到了就回调 onReady。返回取消函数（场景销毁后不再回调）。 */
export function startLandmarkArt(deps: LandmarkArtDeps): () => void {
  let live = true;
  for (const plan of planLandmarks(deps.markers)) {
    void deps.loader.get(rid(plan.artId)).then((r) => {
      if (!live || r.status !== "ready" || deps.parent.destroyed) return;
      const node = buildNode(plan, r.value, deps.palette);
      deps.onReady({ id: plan.entryId, x: plan.x, y: plan.y, node, footprint: artFootprint(plan, plan.fit, boundsToSource(measure(r.value), plan.fit, r.value.width)) });
    });
  }
  return () => {
    live = false;
  };
}
