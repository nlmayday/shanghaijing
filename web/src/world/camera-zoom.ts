// 场景镜头系数（world-projection.md §2）：每张地图或场地可以给一个不小于 0.6 的系数（默认 1），
// 进入该场地时镜头平滑切换；同一场地所有玩家、所有设备用同一个系数，玩家不能自己拉远，所以这里只有场景能设目标。
import { MIN_CAMERA_ZOOM, type WhiteboxMap } from "./map";

export const MIN_SCENE_ZOOM = MIN_CAMERA_ZOOM;

export interface ZoomController {
  /** 场景决定的目标系数；低于下限按下限。 */
  setTarget(zoom: number): void;
  tick(dtMs: number): void;
  current(): number;
}

const smooth = (t: number): number => t * t * (3 - 2 * t);

export function createZoomController(transitionMs: number): ZoomController {
  let from = 1;
  let to = 1;
  let elapsed = transitionMs;
  let value = 1;
  return {
    setTarget(zoom) {
      const next = Math.max(MIN_SCENE_ZOOM, zoom);
      if (next === to) return;
      from = value;
      to = next;
      elapsed = 0;
    },
    tick(dtMs) {
      if (elapsed >= transitionMs) return;
      elapsed = Math.min(transitionMs, elapsed + dtMs);
      value = elapsed >= transitionMs ? to : from + (to - from) * smooth(elapsed / transitionMs);
    },
    current: () => value,
  };
}

/** 角色所在位置的系数：落在给了系数的场地里取场地值（多个取最小），否则取地图默认。 */
export function sceneZoomAt(map: WhiteboxMap, pos: { readonly x: number; readonly y: number }): number {
  let zoom: number | undefined;
  for (const z of map.zones) {
    if (z.cameraZoom === undefined || Math.hypot(pos.x - z.x, pos.y - z.y) > z.r) continue;
    zoom = zoom === undefined ? z.cameraZoom : Math.min(zoom, z.cameraZoom);
  }
  return zoom ?? map.cameraZoom;
}
