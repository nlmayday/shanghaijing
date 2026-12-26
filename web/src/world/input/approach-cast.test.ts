// 总指挥 2026-12-26 手感裁定①：攻击型技能、选中的怪在射程外时先走近再放；射程内或没有选中怪时照常按鼠标指向放。
// 走近后放的那一下不带鼠标指向（鼠标位置是按下时的，走近后早已不对），由施放逻辑朝目标放。
import { describe, expect, it } from "vitest";
import type { WorldAimInput } from "./skill-input";
import { castWithApproach } from "./approach-cast";

const AIM: WorldAimInput = { dir: { x: 1, y: 0 }, fraction: 0.5 };
const NO_DIR: WorldAimInput = { dir: null, fraction: 0 };

function run(result: "now" | "approach" | "none", display = { offensive: true, rangeM: 3 }) {
  const casts: WorldAimInput[] = [];
  const ranges: number[] = [];
  let later: (() => void) | null = null;
  const combat = {
    approachThen: (rangeMm: number, cast: () => void) => {
      ranges.push(rangeMm);
      if (result === "now") cast();
      if (result === "approach") later = cast;
      return result;
    },
  };
  castWithApproach(display, combat, (aim) => casts.push(aim), AIM);
  return { casts, ranges, arrive: () => later?.() };
}

describe("走近再放（施放入口）", () => {
  it("射程内：立即按鼠标指向放；射程按毫米传", () => {
    const r = run("now");
    expect(r.ranges).toEqual([3000]);
    expect(r.casts).toEqual([AIM]);
  });

  it("射程外：先不放，走到后朝目标放（不带鼠标指向）", () => {
    const r = run("approach");
    expect(r.casts).toEqual([]);
    r.arrive();
    expect(r.casts).toEqual([NO_DIR]);
  });

  it("没有选中怪：照常按鼠标指向放", () => {
    expect(run("none").casts).toEqual([AIM]);
  });

  it("非攻击型或没有射程上限的技能：不走近，直接放", () => {
    expect(run("approach", { offensive: false, rangeM: 3 }).casts).toEqual([AIM]);
    const inf = run("approach", { offensive: true, rangeM: Number.POSITIVE_INFINITY });
    expect(inf.ranges).toEqual([]);
    expect(inf.casts).toEqual([AIM]);
  });
});
