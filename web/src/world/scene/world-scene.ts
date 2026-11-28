// PixiJS 场景：图层（地表、地物、单位、特效、调试）、镜头、视口留边。
// 世界容器按 viewTransform 整体缩放，任何窗口都只显示基准 844×390 的世界范围。
import { Application, Container, Graphics } from "pixi.js";
import { clampCamera, viewTransform, worldOrigin, type CameraPos } from "../camera";
import type { WhiteboxMap } from "../map";
import { worldToScreen, type WorldPoint } from "../projection";
import type { Palette } from "./palette";
import { drawGround, drawLandmark } from "./whitebox";

export interface WorldLayers {
  readonly ground: Container;
  readonly objects: Container;
  readonly units: Container;
  readonly fx: Container;
  readonly debug: Container;
}

export interface WorldScene {
  readonly app: Application;
  readonly layers: WorldLayers;
  readonly palette: Palette;
  /** 镜头跟随的世界点（会被夹在地图内）。 */
  follow(target: WorldPoint): CameraPos;
  /** 窗口像素 → 基准逻辑像素（相对世界容器原点），给点地输入用。 */
  toLogical(clientX: number, clientY: number): { sx: number; sy: number };
  destroy(): void;
}

function makeLayers(world: Container): WorldLayers {
  const make = (label: string): Container => {
    const c = new Container({ label });
    world.addChild(c);
    return c;
  };
  return { ground: make("ground"), objects: make("objects"), units: make("units"), fx: make("fx"), debug: make("debug") };
}

export async function createWorldScene(host: HTMLElement, map: WhiteboxMap, palette: Palette): Promise<WorldScene> {
  const app = new Application();
  await app.init({
    resizeTo: host,
    background: palette.bg,
    antialias: true,
    autoDensity: true,
    resolution: Math.min(window.devicePixelRatio || 1, 2),
  });
  host.appendChild(app.canvas);

  const world = new Container({ label: "world" });
  const mask = new Graphics();
  app.stage.addChild(world, mask);
  world.mask = mask;
  const layers = makeLayers(world);
  layers.ground.addChild(drawGround(map, palette));
  for (const lm of map.landmarks) {
    const node = drawLandmark(lm.heightM, palette);
    const p = worldToScreen(lm);
    node.position.set(p.sx, p.sy);
    node.label = lm.id;
    layers.objects.addChild(node);
  }

  let camera: CameraPos = clampCamera(map.bounds, map.spawn);
  const layout = (): void => {
    const view = viewTransform(app.screen.width, app.screen.height);
    const origin = worldOrigin(camera, view);
    world.scale.set(view.scale);
    world.position.set(origin.x, origin.y);
    mask.clear().rect(view.offsetX, view.offsetY, view.viewW, view.viewH).fill({ color: 0xffffff });
  };
  app.renderer.on("resize", layout);
  layout();

  return {
    app,
    layers,
    palette,
    follow(target) {
      camera = clampCamera(map.bounds, target);
      layout();
      return camera;
    },
    toLogical(clientX, clientY) {
      const rect = app.canvas.getBoundingClientRect();
      const local = world.toLocal({ x: clientX - rect.left, y: clientY - rect.top });
      return { sx: local.x, sy: local.y };
    },
    destroy() {
      app.renderer.off("resize", layout);
      app.destroy({ removeView: true }, { children: true });
    },
  };
}
