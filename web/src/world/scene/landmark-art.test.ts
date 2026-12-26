import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { worldToScreen } from "../projection";
import { sortByFoot } from "../sorting";
import type { BakedMarker } from "../predict/bake-types";
import { type ArtFit, anchorFraction, artFootprint, artScale, boundsToSource, loadedScale, landmarkArtOf, opaqueBounds, planLandmarks, texPointToLogical } from "./landmark-art";

const MOON = "ENV_W01MOONSHRINE_DEFAULT_LANDMARK_V001";
const CAMP = "ENV_W01HUNTERCAMP_DEFAULT_LANDMARK_V001";
const marker = (id: string, xM: number, yM: number, type = "LANDMARK", artId: string | null = null): BakedMarker => ({ id, type, xMm: xM * 1000, yMm: yM * 1000, radiusMm: 0, enabled: artId !== null, artId });
// 与 w01 烘焙产物一致（后端 f71bdb1a）：只有古祠与旧营带 art_id。
const W01 = [
  marker("lm_qh_duanwei", 70, 91),
  marker("lm_qh_guci", 184, 148, "LANDMARK", MOON),
  marker("lm_qh_huohuolin", 84, 150),
  marker("lm_qh_liexi", 200, 54),
  marker("lm_qh_lieying", 48, 72, "LANDMARK", CAMP),
  marker("lm_qh_dujietai", 36, 136),
];
const fitOf = (id: string): ArtFit => {
  const f = (config.landmarkArt.byResource as Record<string, { srcSizePx: number[]; anchorPx: number[]; srcPxPerM: number }>)[id];
  if (!f) throw new Error(`no fit for ${id}`);
  return f;
};

describe("地标美术：标记到图的映射（只影响画面）", () => {
  it("古祠与旧营各有一张图，其余标记没有", () => {
    expect(landmarkArtOf(W01[1] as BakedMarker)).toBe(MOON);
    expect(landmarkArtOf(W01[4] as BakedMarker)).toBe(CAMP);
    expect(landmarkArtOf(W01[0] as BakedMarker)).toBeNull();
  });

  it("只看烘焙标记的 artId，不再按标记 id 查客户端映射表", () => {
    expect(landmarkArtOf(marker("lm_qh_guci", 184, 148))).toBeNull();
    expect(landmarkArtOf(marker("lm_new", 1, 1, "LANDMARK", CAMP))).toBe(CAMP);
  });

  it("按标记坐标（毫米换米）生成节点，不管 enabled；没图的标记不生成节点", () => {
    const plans = planLandmarks(W01);
    expect(plans.map((p) => [p.markerId, p.artId, p.x, p.y])).toEqual([
      ["lm_qh_guci", MOON, 184, 148],
      ["lm_qh_lieying", CAMP, 48, 72],
    ]);
  });

  it("规格先取资源清单的 fit（后端 23aa4de8），清单没有再退回 render-config；两处都没有不画", () => {
    const fromManifest: ArtFit = { srcSizePx: [1536, 1024], anchorPx: [700, 800], srcPxPerM: 96, shadowRadiiM: [1, 1], shadowAlpha: 0.2 };
    const NEW = "ENV_W01CAMP_TENTA_LANDMARK_V001";
    const lookup = (id: string): ArtFit | undefined => (id === MOON || id === NEW ? fromManifest : undefined);
    const plans = planLandmarks([...W01, marker("lm_new", 30, 30, "LANDMARK", NEW), marker("lm_none", 1, 1, "LANDMARK", "ENV_X_DEFAULT_LANDMARK_V001")], lookup);
    expect(plans.map((p) => [p.markerId, p.fit])).toEqual([
      ["lm_qh_guci", fromManifest],
      ["lm_qh_lieying", fitOf(CAMP)],
      ["lm_new", fromManifest],
    ]);
  });

  it("烘焙摆件（props）和地标一起画：坐标毫米换米、带镜像，条目 ID 加 prop- 前缀；没有规格的摆件不画", () => {
    const fit: ArtFit = { srcSizePx: [1536, 1024], anchorPx: [768, 900], srcPxPerM: 96 };
    const FENCE = "ENV_W01CAMP_FENCESTRAIGHT_LANDMARK_V001";
    const props = [
      { id: "qh_fence_nw#1", artId: FENCE, xMm: 10000, yMm: 46000, mirror: true },
      { id: "qh_x", artId: "ENV_NOFIT_LANDMARK_V001", xMm: 0, yMm: 0, mirror: false },
    ];
    const plans = planLandmarks([], (id) => (id === FENCE ? fit : undefined), props);
    expect(plans).toEqual([{ entryId: "prop-qh_fence_nw#1", markerId: "qh_fence_nw#1", artId: FENCE, x: 10, y: 46, fit, mirror: true }]);
    expect(planLandmarks(W01).every((p) => p.mirror === false)).toBe(true);
  });

  it("不是 LANDMARK 类型的标记即使 id 对得上也不画", () => {
    expect(planLandmarks([marker("lm_qh_guci", 1, 1, "GATE")])).toEqual([]);
  });

  it("叙事点摆件（NARRATIVE，w01 v3）按地标同样画进排序层，但只在后端启用后画；VIEWPOINT、EVENT 不画", () => {
    const NP1 = "ENV_NPQH1_DEFAULT_LANDMARK_V001";
    const NP2 = "ENV_NPQH2_DEFAULT_LANDMARK_V002";
    const off = { ...marker("np_qh_1", 104, 44, "NARRATIVE", NP1), enabled: false };
    const on = { ...marker("np_qh_2", 150, 96, "NARRATIVE", NP2), enabled: true };
    const others = [{ ...marker("vp_1", 10, 10, "VIEWPOINT", NP1), enabled: true }, { ...marker("ev_1", 12, 12, "EVENT", NP1), enabled: true }];
    expect(planLandmarks([off, on, ...others]).map((p) => [p.markerId, p.artId, p.x, p.y])).toEqual([["np_qh_2", NP2, 150, 96]]);
    expect(planLandmarks([{ ...off, enabled: true }]).map((p) => p.markerId)).toEqual(["np_qh_1"]);
  });

  it("两件叙事摆件有画面规格：脚底锚点取美术交付说明", () => {
    expect(fitOf("ENV_NPQH1_DEFAULT_LANDMARK_V001").anchorPx).toEqual([768, 889]);
    expect(fitOf("ENV_NPQH2_DEFAULT_LANDMARK_V002").anchorPx).toEqual([768, 898]);
  });
});

describe("地标美术：源图像素到逻辑像素", () => {
  const fit = fitOf(MOON);
  it("古祠锚点 (768,880)、每米 96 像素；缩放 = 一米菱形宽 60 ÷ 96", () => {
    expect(fit.anchorPx).toEqual([768, 880]);
    expect(fit.srcPxPerM).toBe(96);
    expect(artScale(fit)).toBeCloseTo(0.625, 6);
    expect(fitOf(CAMP).anchorPx).toEqual([768, 720]);
  });

  it("锚点自己落在节点原点；向东一米（源图 +48,-24）正好是投影的一米", () => {
    expect(texPointToLogical(fit, 768, 880)).toEqual({ sx: 0, sy: 0 });
    const east = texPointToLogical(fit, 768 + 48, 880 - 24);
    const w = worldToScreen({ x: 1, y: 0 });
    expect(east.sx).toBeCloseTo(w.sx, 6);
    expect(east.sy).toBeCloseTo(w.sy, 6);
  });

  it("高度方向：源图一米高 59 像素，换算后接近 metreHeightPx", () => {
    expect(Math.abs(texPointToLogical(fit, 768, 880 - 59).sy)).toBeCloseTo(config.metreHeightPx, 0);
  });
});

describe("地标美术：资源包里的图比源图小（1024 对 1536）", () => {
  const fit = fitOf(MOON);
  it("精灵缩放按源图宽折算，缩小的图放大回去后一米仍是 60 逻辑像素宽", () => {
    expect(loadedScale(fit, 1536)).toBeCloseTo(0.625, 6);
    expect(loadedScale(fit, 1024)).toBeCloseTo(0.9375, 6);
    expect(96 * (1024 / 1536) * loadedScale(fit, 1024)).toBeCloseTo(60, 6);
  });

  it("锚点比例按源图尺寸算（古祠 0.5、880/1024），不随加载图大小变", () => {
    const a = anchorFraction(fit);
    expect(a.x).toBeCloseTo(0.5, 6);
    expect(a.y).toBeCloseTo(880 / 1024, 6);
  });

  it("不透明范围从加载图折回源图像素", () => {
    expect(boundsToSource({ minX: 100, maxX: 600, minY: 50, maxY: 400 }, fit, 1024)).toEqual({ minX: 150, maxX: 900, minY: 75, maxY: 600 });
  });
});

describe("地标美术：遮挡包围框取精灵实际不透明范围", () => {
  const fit = fitOf(MOON);
  it("opaqueBounds 找出 alpha 超过阈值的像素范围，全透明为 null", () => {
    const w = 4;
    const h = 3;
    const px = new Uint8ClampedArray(w * h * 4);
    expect(opaqueBounds(px, w, h)).toBeNull();
    px[(1 * w + 2) * 4 + 3] = 255;
    px[(2 * w + 1) * 4 + 3] = 200;
    px[3] = 3;
    expect(opaqueBounds(px, w, h)).toEqual({ minX: 1, maxX: 2, minY: 1, maxY: 2 });
  });

  it("包围框：向上到最高不透明行、左右取离锚点更远的一侧，按缩放换成逻辑像素", () => {
    const f = artFootprint({ x: 10, y: 10 }, fit, { minX: 300, maxX: 1100, minY: 100, maxY: 900 });
    expect(f.x).toBe(10);
    expect(f.y).toBe(10);
    expect(f.halfWidthPx).toBeCloseTo(468 * 0.625, 6);
    expect(f.heightPx).toBeCloseTo(780 * 0.625, 6);
  });
});

describe("地标美术：排序深度", () => {
  it("角色在古祠前面（离镜头近）画在它上面，在后面则被它盖住", () => {
    const lm = { id: "lm-guci", x: 184, y: 148 };
    const front = { id: "front", x: 184, y: 146 };
    const behind = { id: "behind", x: 184, y: 151 };
    expect(sortByFoot([front, lm, behind]).map((e) => e.id)).toEqual(["behind", "lm-guci", "front"]);
  });
});
