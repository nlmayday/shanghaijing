// 世界原型的装配：场景 + 输入 + 本地预测移动 + 镜头跟随。P0 只读本地假数据。
import { createAuthoritativeStore } from "../state/store";
import protoConfig from "./data/proto-config.json";
import { bindDom } from "./input/bind-dom";
import { createJoystick, type JoystickSizes, type JoystickState } from "./input/joystick";
import { createMoveInput } from "./input/move-input";
import type { WhiteboxMap } from "./map";
import { createMover, type MoverNotice, type Pos } from "./movement/mover";
import { buildNavGrid } from "./movement/navgrid";
import { screenToWorld, worldToScreen } from "./projection";
import { drawPlayerMarker, drawTargetMarker } from "./scene/markers";
import type { Palette } from "./scene/palette";
import { createWorldScene } from "./scene/world-scene";

export interface SessionHooks {
  readonly onNotice: (notice: MoverNotice) => void;
  readonly onJoystick: (state: JoystickState) => void;
}

export interface WorldSession {
  readonly scene: Awaited<ReturnType<typeof createWorldScene>>;
  position(): Pos;
  destroy(): void;
}

export async function createWorldSession(
  host: HTMLElement,
  map: WhiteboxMap,
  palette: Palette,
  joystickSizes: JoystickSizes,
  hooks: SessionHooks,
): Promise<WorldSession> {
  const scene = await createWorldScene(host, map, palette);
  const store = createAuthoritativeStore<Pos, Pos>();
  store.applyServer(map.spawn, 1); // 假的“服务端快照”：出生点
  const player = drawPlayerMarker(palette);
  const target = drawTargetMarker(palette);
  scene.layers.units.addChild(player);
  scene.layers.fx.addChild(target);

  const input = createMoveInput({ now: () => performance.now(), emit: (i) => onIntent(i) });
  const mover = createMover({
    map,
    nav: buildNavGrid(map, protoConfig.pathing.cellSizeM),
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

  const frame = (): void => {
    mover.tick(scene.app.ticker.deltaMS, performance.now());
    const pos = mover.position();
    const p = worldToScreen(pos);
    player.position.set(p.sx, p.sy);
    scene.follow(pos);
  };
  scene.app.ticker.add(frame);

  return {
    scene,
    position: () => mover.position(),
    destroy() {
      unbind();
      scene.app.ticker.remove(frame);
      scene.destroy();
    },
  };
}
