// 滚轮拉近的输入（总指挥 2026-12-27）：只认直接落在画布上的滚轮（界面窗口、HUD 元素上的滚轮留给它们自己滚动）；
// 一格鼠标滚轮换一档，触控板小步累积够一格才换（user-zoom.ts 的 createWheelStepper）。返回解绑函数。
import { createWheelStepper } from "../user-zoom";

export function bindWheelZoom(canvas: HTMLElement, stepDelta: number, onStep: (direction: number) => void): () => void {
  const step = createWheelStepper(stepDelta);
  const onWheel = (e: WheelEvent): void => {
    if (e.target !== canvas) return;
    e.preventDefault();
    const direction = step(e.deltaY);
    if (direction !== 0) onStep(direction);
  };
  canvas.addEventListener("wheel", onWheel, { passive: false });
  return () => canvas.removeEventListener("wheel", onWheel);
}
