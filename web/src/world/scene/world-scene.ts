// PixiJS 场景：图层（地表、地物、单位、特效、调试）、镜头、视口留边。
// 世界容器按固定像素缩放（camera-frame.ts）；窗口比 1920×1080 大时，上限框外盖遮罩，特效、伤害数字、预警按框裁掉，
// 单位与掉落由各自的层按 limit() 过滤（scene/limit-filter.ts）。
import { Application, Container, Graphics, RenderLayer } from "pixi.js";
import { viewTransform, worldOrigin, type CameraPos } from "../camera";
import { visibleFrame } from "../camera-frame";
import { createFramePacer } from "../frame-pacer";
import type { WhiteboxMap } from "../map";
import type { WorldPoint } from "../projection";
import { ZONES_DEFAULT } from "../debug-mode";
import { worldToScreen } from "../projection";
import { createGround, type GroundSource } from "./ground";
import { followCamera, limitFilter, veilRings, type LimitFilter } from "./limit-filter";
import { demoMaterialWithPlaza } from "./ground-noise";

/** 演示分布里出生点石板地的半径（米），只在烘焙地表层接上之前用。 */
const DEMO_PLAZA_M = 5;
import type { Palette } from "./palette";
import { createProceduralGroundSource } from "./procedural-ground";
import { drawMapEdge } from "./map-edge";
import { drawBlockers, drawSites, drawZones, type BlockerArt } from "./whitebox";
import { createResolutionGovernor, initialResolution, type RenderClarity, type ResolutionConfig } from "../render-resolution";
import renderConfig from "../render-config.json";
import { PIXI_INIT_OPTIONS, prepareCanvas } from "./pixi-setup";

const RESOLUTION: ResolutionConfig = renderConfig.resolution;

export interface WorldLayers {
  readonly ground: Container;
  /** 贴地的地物（地表装饰、掉落圈），不参与遮挡排序。 */
  readonly objects: Container;
  /** 单位与地标：按脚底位置排序（world-projection.md §3）。 */
  readonly units: Container;
  readonly fx: Container;
  /** 伤害数字（P1-C11）。 */
  readonly damage: Container;
  /** 地面预警（P1-C11）：高于单位与伤害数字，轮廓与填充半透明，不挡住下面的角色。 */
  readonly telegraph: Container;
  /** 头顶名字与血条（2026-12-26）：在预警之上，只改绘制顺序，见 LAYER_ORDER。 */
  readonly labels: RenderLayer;
  readonly debug: Container;
}

export interface WorldScene {
  readonly app: Application;
  readonly layers: WorldLayers;
  readonly palette: Palette;
  /** 镜头跟随的世界点（会被夹在地图内）；zoom 是当前场景镜头系数。 */
  follow(target: WorldPoint, zoom?: number): CameraPos;
  /** 玩法区域调试色（安全区、刷怪带）开关。 */
  setZonesVisible(visible: boolean): void;
  /** 换地面来源（地表图集加载完成后替换程序化地面，P1-C20）。 */
  replaceGround(source: GroundSource): void;
  /** 地表图集到位后，阻挡石台的顶面换成石材贴图（P2 画面验收）。 */
  /** 阻挡的岩石顶面与崖面到了就重画阻挡（缺的那项照旧退回平涂）。 */
  setBlockerArt(art: BlockerArt): void;
  /** 帧率上限（设置项）；0 表示不限。按屏幕刷新对齐，不用 PixiJS 自带的 maxFPS（它会周期性丢帧）。 */
  setMaxFps(fps: number): void;
  /** 画面清晰度（设置项）：决定渲染分辨率，自动档在帧率持续偏低时降一档（world/render-resolution.ts）。 */
  setClarity(clarity: RenderClarity): void;
  /** 当前渲染分辨率（窗口像素的倍数），给性能采样用。 */
  resolution(): number;
  /** 震屏偏移（窗口像素，P1 v0.1），只移动画面，不动镜头位置。 */
  setShake(dx: number, dy: number): void;
  /** 世界容器当前的缩放（窗口像素 / 逻辑像素），头顶内容据此保持屏幕大小。 */
  worldScale(): number;
  /** 当前镜头与窗口下的上限框过滤（大屏规则）：框外的单位、掉落不画。 */
  limit(): LimitFilter;
  /** 窗口像素 → 基准逻辑像素（相对世界容器原点），给点地输入用。 */
  toLogical(clientX: number, clientY: number): { sx: number; sy: number };
  /** 基准逻辑像素（相对世界容器原点）→ 窗口像素：toLogical 的逆，给贴着实体摆界面用（NPC 菜单）。 */
  toClient(sx: number, sy: number): { x: number; y: number };
  destroy(): void;
}

/** 图层从下到上的顺序。预警在角色、怪物、伤害数字之上（04_ux/01：预警不被角色遮住）。 */
/** 头顶名字与血条在预警之上的名字层（总指挥 2026-12-26：名字压在红色预警下看不清）；身体仍在预警之下。 */
// 伤害数字层在名字层之上（总指挥 2026-12-26 伤害数字二改）。
export const LAYER_ORDER = ["ground", "objects", "units", "fx", "telegraph", "labels", "damage", "debug"] as const;

export function makeLayers(world: Container): WorldLayers {
  // 名字层只改绘制顺序：挂上来的头顶名字条仍是角色节点的子级，位置、显隐跟着角色。
  const makeLabels = (): RenderLayer => {
    const layer = new RenderLayer();
    layer.label = "labels";
    world.addChild(layer);
    return layer;
  };
  const make = (label: string): Container => {
    const c = new Container({ label });
    world.addChild(c);
    return c;
  };
  // 按 LAYER_ORDER 的顺序挂上（对象字面量按书写顺序求值）。
  return {
    ground: make("ground"),
    objects: make("objects"),
    units: make("units"),
    fx: make("fx"),
    telegraph: make("telegraph"),
    labels: makeLabels(),
    damage: make("damage"),
    debug: make("debug"),
  };
}

/** 某点（米）的地表材质；不给时用演示分布（原型页、开发页）。世界会话传入烘焙地表层（P1-C20）。 */
export type MaterialAt = (xM: number, yM: number) => string;

export async function createWorldScene(host: HTMLElement, map: WhiteboxMap, palette: Palette, materialAt?: MaterialAt): Promise<WorldScene> {
  const app = new Application();
  await app.init({
    ...PIXI_INIT_OPTIONS,
    resizeTo: host,
    background: palette.bg,
    // 不开多重采样：2D 精灵用不上，高分辨率下最费 GPU 填充率（总指挥 2026-12-15 性能清单②）。
    antialias: false,
    autoDensity: true,
    resolution: initialResolution("auto", window.devicePixelRatio, RESOLUTION),
  });
  prepareCanvas(app.canvas);
  host.appendChild(app.canvas);
  // 世界循环由这里的 requestAnimationFrame 驱动，帧率上限按屏幕刷新对齐（frame-pacer.ts）。
  app.ticker.stop();
  const pacer = createFramePacer();
  let governor = createResolutionGovernor("auto", window.devicePixelRatio, RESOLUTION);
  const applyResolution = (r: number): void => {
    if (app.renderer.resolution !== r) app.renderer.resize(app.screen.width, app.screen.height, r);
  };
  let rafId = 0;
  const loop = (t: number): void => {
    rafId = requestAnimationFrame(loop);
    // 标签页在后台时不更新、不渲染（性能清单⑤）；回到前台后照常跑，世界状态由网络快照追上。
    if (document.hidden) return;
    const next = governor.sample(t);
    if (next !== null) applyResolution(next);
    if (pacer.shouldRun(t)) app.ticker.update(t);
  };
  rafId = requestAnimationFrame(loop);

  const world = new Container({ label: "world" });
  const mask = new Graphics();
  const veil = new Graphics({ label: "veil" });
  app.stage.addChild(world, mask, veil);
  world.mask = mask;
  const layers = makeLayers(world);
  // 大屏规则：特效、伤害数字、预警按上限框裁掉（框外一点都不画），单位与掉落另由 limit() 过滤。
  const clipped = [layers.fx, layers.damage, layers.telegraph].map((layer) => {
    const clip = new Graphics();
    app.stage.addChild(clip);
    layer.mask = clip;
    return clip;
  });
  // 地面来源可替换：现在是程序化地面，地表图集到位后（P1-C20）换成图集实现。
  // 材质分布：世界会话给烘焙地表层；没给时用演示分布（草地上的泥路，出生点一圈石板地）。
  const ground = createGround(map, createProceduralGroundSource(palette, materialAt ?? demoMaterialWithPlaza(map.spawn, DEMO_PLAZA_M)));
  let blockers = drawBlockers(map, palette);
  // 地图外沿：地表延伸出去一圈，上面盖由透明渐暗到底色的带（不露黑三角）。
  const edge = drawMapEdge(map.bounds.width, map.bounds.height, { marginM: renderConfig.ground.edgeMarginM, steps: renderConfig.ground.edgeSteps }, palette.bg);
  layers.ground.addChild(ground.node, edge, blockers);
  // 区域调试色贴地，画在单位下面（所以放在 objects 层，不放 debug 层）。
  const zones = drawZones(map, palette);
  zones.visible = ZONES_DEFAULT;
  // 精英点、妖王场地、区域出口的地点圈：常显，同样贴地画在单位下面（P2-C14）。
  layers.objects.addChild(drawSites(map, palette), zones);
  layers.units.sortableChildren = true;

  let zoom = map.cameraZoom;
  let camera: CameraPos = followCamera(map.spawn);
  let shake = { dx: 0, dy: 0 };
  const layout = (): void => {
    const view = viewTransform(app.screen.width, app.screen.height);
    const origin = worldOrigin(camera, view, zoom);
    world.scale.set(view.scale * zoom);
    world.position.set(origin.x + shake.dx, origin.y + shake.dy);
    mask.clear().rect(view.offsetX, view.offsetY, view.viewW, view.viewH).fill({ color: 0xffffff });
    ground.cull(camera, zoom, visibleFrame(app.screen.width, app.screen.height));
    drawVeil(veil, clipped, app.screen.width, app.screen.height, palette.veil);
  };
  app.renderer.on("resize", layout);
  layout();

  return {
    app,
    replaceGround: (source) => ground.replaceSource(source),
    setBlockerArt(art) {
      const next = drawBlockers(map, palette, art);
      layers.ground.addChildAt(next, layers.ground.getChildIndex(blockers));
      blockers.destroy({ children: true });
      blockers = next;
    },
    layers,
    palette,
    follow(target, nextZoom = zoom) {
      zoom = nextZoom;
      // 镜头始终以本人为中心（不按地图边夹住）；地图外画底色，上限框外仍在遮罩下。
      camera = followCamera(target);
      layout();
      return camera;
    },
    setMaxFps(fps) {
      pacer.setCap(fps);
    },
    setClarity(clarity) {
      governor = createResolutionGovernor(clarity, window.devicePixelRatio, RESOLUTION);
      applyResolution(governor.current());
    },
    resolution: () => app.renderer.resolution,
    setZonesVisible(visible) {
      zones.visible = visible;
    },
    setShake(dx, dy) {
      shake = { dx, dy };
    },
    worldScale: () => world.scale.x,
    limit: () => limitFilter(worldToScreen(camera), app.screen.width, app.screen.height, zoom),
    toLogical(clientX, clientY) {
      const rect = app.canvas.getBoundingClientRect();
      const local = world.toLocal({ x: clientX - rect.left, y: clientY - rect.top });
      return { sx: local.x, sy: local.y };
    },
    toClient(sx, sy) {
      const rect = app.canvas.getBoundingClientRect();
      const g = world.toGlobal({ x: sx, y: sy });
      return { x: g.x + rect.left, y: g.y + rect.top };
    },
    destroy() {
      cancelAnimationFrame(rafId);
      app.renderer.off("resize", layout);
      app.destroy({ removeView: true }, { children: true });
    },
  };
}

/** 遮罩环（窗口像素）与裁剪框：没有遮罩时裁剪框就是整个窗口。 */
function drawVeil(veil: Graphics, clips: readonly Graphics[], w: number, h: number, color: number): void {
  const rings = veilRings(w, h);
  veil.clear();
  for (const r of rings) {
    veil.rect(r.outer.x, r.outer.y, r.outer.w, r.outer.h).fill({ color, alpha: r.alpha });
    veil.rect(r.inner.x, r.inner.y, r.inner.w, r.inner.h).cut();
  }
  const box = rings[0]?.inner ?? { x: 0, y: 0, w, h };
  for (const c of clips) c.clear().rect(box.x, box.y, box.w, box.h).fill({ color: 0xffffff });
}
