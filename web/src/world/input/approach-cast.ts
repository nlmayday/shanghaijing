// 走近再放的施放入口（总指挥 2026-12-26 手感裁定①）：攻击型技能、选中的怪在射程外时先走近再放；
// 射程内或没有选中怪时照常按鼠标指向放。走近后放的那一下不带鼠标指向，由施放逻辑朝目标放。判定照旧在服务端。
import type { WorldAimInput } from "./skill-input";

const MM_PER_M = 1000;
const TOWARD_TARGET: WorldAimInput = { dir: null, fraction: 0 };

export interface ApproachCombat {
  approachThen(rangeMm: number, cast: () => void): "now" | "approach" | "none";
}

export function castWithApproach(
  display: { readonly offensive: boolean; readonly rangeM: number },
  combat: ApproachCombat,
  cast: (aim: WorldAimInput) => void,
  aim: WorldAimInput,
): void {
  if (!display.offensive || !Number.isFinite(display.rangeM) || display.rangeM <= 0) {
    cast(aim);
    return;
  }
  let arrived = false;
  const result = combat.approachThen(Math.round(display.rangeM * MM_PER_M), () => cast(arrived ? TOWARD_TARGET : aim));
  if (result === "approach") arrived = true;
  else if (result === "none") cast(aim);
}
