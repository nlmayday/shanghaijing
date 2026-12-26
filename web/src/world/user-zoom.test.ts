// 滚轮拉近（总指挥 2026-12-27 裁定）：只能拉近，不能比场景配置的视野更远；档位与上限在 render-config 的 userZoom；
// 一格滚轮一档（触控板的小步累积到一格才换档）；档位存本地设置，换图保留。
import { describe, expect, it } from "vitest";
import config from "./render-config.json";
import { combinedZoom, createWheelStepper, readUserZoomLevel, stepZoomLevel, USER_ZOOM_KEY, userZoomFactor, writeUserZoomLevel } from "./user-zoom";

const LEVELS = config.userZoom.levels;

describe("滚轮拉近的档位", () => {
  it("配置从 1 倍起、逐档变大、上限 1.6 倍以内", () => {
    expect(LEVELS[0]).toBe(1);
    expect(LEVELS.length).toBeGreaterThanOrEqual(4);
    for (let i = 1; i < LEVELS.length; i++) expect(LEVELS[i]).toBeGreaterThan(LEVELS[i - 1] ?? 0);
    expect(LEVELS[LEVELS.length - 1]).toBeLessThanOrEqual(1.6);
  });

  it("向前滚（deltaY < 0）拉近一档，向后滚退一档，两头夹住", () => {
    expect(stepZoomLevel(0, -1, 5)).toBe(1);
    expect(stepZoomLevel(1, 1, 5)).toBe(0);
    expect(stepZoomLevel(0, 1, 5)).toBe(0);
    expect(stepZoomLevel(4, -1, 5)).toBe(4);
  });

  it("档位换成系数；越界的档位夹回范围", () => {
    expect(userZoomFactor(0)).toBe(1);
    expect(userZoomFactor(LEVELS.length - 1)).toBe(LEVELS[LEVELS.length - 1]);
    expect(userZoomFactor(99)).toBe(LEVELS[LEVELS.length - 1]);
    expect(userZoomFactor(-3)).toBe(1);
  });

  it("镜头系数 = 场景系数 × 拉近系数，拉近系数不小于 1：任何时候都不比场景视野更远", () => {
    expect(combinedZoom(0.8, 1.3)).toBeCloseTo(1.04);
    expect(combinedZoom(1, 0.5)).toBe(1);
    expect(combinedZoom(0.8, 1)).toBe(0.8);
  });
});

describe("滚轮累积", () => {
  it("一格鼠标滚轮（100）换一档；触控板小步累积够一格才换", () => {
    const step = createWheelStepper(config.userZoom.wheelStepDelta);
    expect(step(-100)).toBe(-1);
    expect(step(-30)).toBe(0);
    expect(step(-30)).toBe(0);
    expect(step(-50)).toBe(-1);
    expect(step(240)).toBe(1);
  });

  it("反向滚动清掉没用完的累积", () => {
    const step = createWheelStepper(100);
    expect(step(-60)).toBe(0);
    expect(step(60)).toBe(0);
    expect(step(50)).toBe(1);
  });
});

describe("本地设置", () => {
  const memory = (): Pick<Storage, "getItem" | "setItem"> => {
    const m = new Map<string, string>();
    return { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v) };
  };

  it("写入后读回同一档；没存过、坏值、越界按第 0 档", () => {
    const s = memory();
    expect(readUserZoomLevel(s)).toBe(0);
    writeUserZoomLevel(s, 3);
    expect(readUserZoomLevel(s)).toBe(3);
    s.setItem(USER_ZOOM_KEY, "abc");
    expect(readUserZoomLevel(s)).toBe(0);
    s.setItem(USER_ZOOM_KEY, "99");
    expect(readUserZoomLevel(s)).toBe(LEVELS.length - 1);
    expect(readUserZoomLevel(null)).toBe(0);
  });

  it("存储不可用（隐私模式抛错）不影响游戏", () => {
    const broken = { getItem: () => { throw new Error("denied"); }, setItem: () => { throw new Error("denied"); } };
    expect(readUserZoomLevel(broken)).toBe(0);
    expect(() => writeUserZoomLevel(broken, 2)).not.toThrow();
  });
});
