// @vitest-environment jsdom
// PixiJS 只装世界画面用到的扩展（世界分包减重，总指挥 2026-12-26）：初始化不自动导入浏览器环境扩展包
// （无障碍层、指针事件系统、DOM 容器，世界不用：输入走 DOM，见 input/bind-dom.ts），滤镜扩展显式导入。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { PIXI_INIT_OPTIONS, prepareCanvas } from "./pixi-setup";

const src = (rel: string): string => readFileSync(fileURLToPath(new URL(rel, import.meta.url)), "utf8");

describe("PixiJS 初始化选项", () => {
  it("不自动导入环境扩展包（manageImports: false）", () => {
    expect(PIXI_INIT_OPTIONS.manageImports).toBe(false);
  });

  it("画布照原来的事件系统那样禁止浏览器默认触控手势（touch-action: none）", () => {
    const canvas = document.createElement("canvas");
    prepareCanvas(canvas);
    expect(canvas.style.touchAction).toBe("none");
  });

  it("世界场景的初始化用这套选项并处理画布；滤镜扩展由本模块导入", () => {
    const scene = src("./world-scene.ts");
    expect(scene).toMatch(/\.\.\.PIXI_INIT_OPTIONS/u);
    expect(scene).toMatch(/prepareCanvas\(app\.canvas\)/u);
    expect(src("./pixi-setup.ts")).toMatch(/import "pixi\.js\/filters";/u);
  });
});
