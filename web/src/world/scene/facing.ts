// 服务端朝向（毫度，0 为东、逆时针，世界坐标）换成屏幕方向：NPC 按出生朝向站（w01 v3，facing_deg）。
import { worldToScreen } from "../projection";

const MDEG_PER_RAD = 180_000 / Math.PI;

export function facingScreenDir(angleMdeg: number): { x: number; y: number } {
  const a = angleMdeg / MDEG_PER_RAD;
  const p = worldToScreen({ x: Math.cos(a), y: Math.sin(a) });
  return { x: p.sx, y: p.sy };
}

/** 屏幕点（像素）。 */
interface ScreenPoint {
  readonly sx: number;
  readonly sy: number;
}

/** NPC 这一帧朝哪：对话中朝玩家（总指挥 2026-12-31，8 向取整由精灵行 directionRow 做，不逐帧平滑），否则按地图的 facing_deg。 */
export function npcFaceDir(npc: ScreenPoint, facingMdeg: number, talking: boolean, self: ScreenPoint | null): { x: number; y: number } {
  if (talking && self !== null) {
    const dx = self.sx - npc.sx;
    const dy = self.sy - npc.sy;
    if (dx !== 0 || dy !== 0) return { x: dx, y: dy };
  }
  return facingScreenDir(facingMdeg);
}
