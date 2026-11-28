// 世界原型的装配：场景 + 输入 + 本地预测移动 + 镜头跟随。P0 只读本地假数据。
import { createAuthoritativeStore } from "../state/store";
import protoConfig from "./data/proto-config.json";
import { bindDom } from "./input/bind-dom";
import { createJoystick, type JoystickSizes, type JoystickState } from "./input/joystick";
import { createMoveInput } from "./input/move-input";
import type { WhiteboxMap } from "./map";
import { createMover, type MoverNotice, type Pos } from "./movement/mover";
import { buildNavGrid } from "./movement/navgrid";
import { createZoomController, sceneZoomAt } from "./camera-zoom";
import { screenToWorld, worldToScreen } from "./projection";
import renderConfig from "./render-config.json";
import { createEntities } from "./scene/entities";
import { drawTargetMarker } from "./scene/markers";
import type { Palette } from "./scene/palette";
import { createWorldScene } from "./scene/world-scene";
import { getSpriteLoader } from "./sprites/sprite-loader";

export interface SessionHooks {
  readonly onNotice: (notice: MoverNotice) => void;
  readonly onJoystick: (state: JoystickState) => void;
}

export interface WorldSession {
  readonly scene: Awaited<ReturnType<typeof createWorldScene>>;
  position(): Pos;
  unitCount(): number;
  setUnitCount(n: number): void;
  destroy(): void;
}

export async function createWorldSession(
  host: HTMLElement,
  map: WhiteboxMap,
  palette: Palette,
  joystickSizes: JoystickSizes,
  hooks: SessionHooks,
  initialUnits: number,
): Promise<WorldSession> {
  const scene = await createWorldScene(host, map, palette);
  const store = createAuthoritativeStore<Pos, Pos>();
  store.applyServer(map.spawn, 1); // 假的“服务端快照”：出生点
  const nav = buildNavGrid(map, protoConfig.pathing.cellSizeM);
  const entities = createEntities({
    map,
    nav,
    sortLayer: scene.layers.units,
    overlay: scene.layers.fx,
    loader: getSpriteLoader(),
    palette,
  });
  entities.setUnitCount(initialUnits);
  const target = drawTargetMarker(palette);
  scene.layers.objects.addChild(target);

  const input = createMoveInput({ now: () => performance.now(), emit: (i) => onIntent(i) });
  const mover = createMover({
    map,
    nav,
    config: protoConfig,
    store,
    notify: (n) => {
      input.clearTarget();
      target.visible = false;
      hooks.onNotice(n);
    },
  });
  function onIntent(intent: Parameters<typeof mover.apply>[0]): void {
    if (intent.kind === "target") {
      const p = worldToScreen(intent);
      target.position.set(p.sx, p.sy);
      target.visible = true;
    } else target.visible = false;
    mover.apply(intent);
  }

  const unbind = bindDom({
    host,
    input,
    joystick: createJoystick(protoConfig.joystick, joystickSizes),
    toWorld: (cx, cy) => {
      const l = scene.toLogical(cx, cy);
      return screenToWorld(l.sx, l.sy, 0);
    },
    onJoystick: hooks.onJoystick,
  });

  let last = mover.position();
  const zoom = createZoomController(renderConfig.sceneZoomTransitionMs);
  const frame = (): void => {
    const now = performance.now();
    const dt = scene.app.ticker.deltaMS;
    mover.tick(dt, now);
    const pos = mover.position();
    const a = worldToScreen(last);
    const b = worldToScreen(pos);
    const moving = b.sx !== a.sx || b.sy !== a.sy;
    entities.movePlayer(pos.x, pos.y, moving ? { x: b.sx - a.sx, y: b.sy - a.sy } : null, now);
    entities.frame(now);
    zoom.setTarget(sceneZoomAt(map, pos));
    zoom.tick(dt);
    scene.follow(pos, zoom.current());
    last = pos;
  };
  scene.app.ticker.add(frame);

  return {
    scene,
    position: () => mover.position(),
    unitCount: () => entities.unitCount(),
    setUnitCount: (n) => entities.setUnitCount(n),
    destroy() {
      unbind();
      scene.app.ticker.remove(frame);
      scene.destroy();
    },
  };
}
