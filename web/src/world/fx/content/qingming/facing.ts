// 剑修表现模块用的朝向计算（放在分包里，免得分包引用世界模块里的文件而把世界模块拉进来）。
import type { FxPointMm } from "../../types";

const MDEG_PER_RAD = 180_000 / Math.PI;

/** 从 from 指向 to 的朝向（千分度，东为 0、逆时针为正）；两点重合返回 null。 */
export function facingTowardMdeg(from: FxPointMm, to: FxPointMm): number | null {
  const dx = to.xMm - from.xMm;
  const dy = to.yMm - from.yMm;
  if (dx === 0 && dy === 0) return null;
  return Math.round(Math.atan2(dy, dx) * MDEG_PER_RAD);
}
