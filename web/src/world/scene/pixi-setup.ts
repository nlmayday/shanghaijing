// PixiJS 只装世界画面用到的扩展（世界分包减重，总指挥 2026-12-26）。
// 默认初始化会动态导入浏览器环境扩展包（无障碍层、指针事件系统、DOM 容器，约 16 KB gzip）。世界画面不用它们：
// 输入走 DOM（input/bind-dom.ts），场景里没有可交互或无障碍对象。渲染、纹理来源、精灵表随主入口注册；
// 滤镜（ColorMatrixFilter）要的滤镜系统在这里显式导入。预算检查按 budget.config.json 的 notLoadedDynamic 不再计入环境扩展包。
import "pixi.js/filters";

export const PIXI_INIT_OPTIONS = { manageImports: false } as const;

/** 原来事件系统会给画布设 touch-action: none（禁止浏览器默认触控手势），这里照做，行为不变。 */
export function prepareCanvas(canvas: HTMLCanvasElement): void {
  canvas.style.touchAction = "none";
}
