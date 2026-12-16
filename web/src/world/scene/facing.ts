// 服务端朝向（毫度，0 为东、逆时针，世界坐标）换成屏幕方向：NPC 按出生朝向站（w01 v3，facing_deg）。
import { worldToScreen } from "../projection";

const MDEG_PER_RAD = 180_000 / Math.PI;

export function facingScreenDir(angleMdeg: number): { x: number; y: number } {
  const a = angleMdeg / MDEG_PER_RAD;
  const p = worldToScreen({ x: Math.cos(a), y: Math.sin(a) });
  return { x: p.sx, y: p.sy };
}
