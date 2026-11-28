import { describe, expect, it } from "vitest";
import { footKey, needsOutline, sortByFoot, type Sortable } from "./sorting";

const at = (id: string, x: number, y: number): Sortable => ({ id, x, y });

describe("遮挡排序", () => {
  it("按脚底位置排序：离镜头远的（东北）先画，近的（西南）后画", () => {
    const order = sortByFoot([at("near", 1, 1), at("far", 10, 10), at("mid", 5, 4)]).map((s) => s.id);
    expect(order).toEqual(["far", "mid", "near"]);
  });

  it("排序键就是脚底投影的屏幕 y", () => {
    expect(footKey(at("a", 2, 3))).toBe(-(2 + 3) * 15);
  });

  it("位置相同时按 ID，结果稳定、与输入顺序无关", () => {
    const a = sortByFoot([at("b", 3, 2), at("a", 2, 3), at("c", 5, 0)]).map((s) => s.id);
    const b = sortByFoot([at("c", 5, 0), at("a", 2, 3), at("b", 3, 2)]).map((s) => s.id);
    expect(a).toEqual(["a", "b", "c"]);
    expect(b).toEqual(a);
  });

  it("不改输入数组", () => {
    const input = [at("near", 1, 1), at("far", 10, 10)];
    sortByFoot(input);
    expect(input.map((s) => s.id)).toEqual(["near", "far"]);
  });
});

describe("被遮挡时显示轮廓", () => {
  // 一座 8 米高、占地约 2 米的地标在 (50,50)
  const shrine = { x: 50, y: 50, halfWidthPx: 60, heightPx: 8 * 36.75 };
  const body = (x: number, y: number) => ({ x, y, halfWidthPx: 20, heightPx: 64 });

  it("角色走到高大地物后方（东北侧，被它挡住）时需要轮廓", () => {
    expect(needsOutline(body(52, 52), [shrine])).toBe(true);
  });

  it("角色在地物前方（西南侧）时不需要", () => {
    expect(needsOutline(body(48, 48), [shrine])).toBe(false);
  });

  it("在后方但横向错开、画面不重叠时不需要", () => {
    expect(needsOutline(body(60, 44), [shrine])).toBe(false);
  });

  it("离得很远的后方也不需要（画面上方超出地物顶部）", () => {
    expect(needsOutline(body(70, 70), [shrine])).toBe(false);
  });
});

describe("排序性能", () => {
  it("两百个单位的排序在一帧（16.7 毫秒）预算的 5% 以内", () => {
    const units = Array.from({ length: 200 }, (_, i) => at(`u${i}`, (i * 37) % 220, (i * 91) % 220));
    for (let i = 0; i < 50; i += 1) sortByFoot(units); // 预热
    const rounds = 500;
    const t0 = performance.now();
    for (let i = 0; i < rounds; i += 1) sortByFoot(units);
    const perSort = (performance.now() - t0) / rounds;
    expect(perSort).toBeLessThan((1000 / 60) * 0.05);
  });
});
