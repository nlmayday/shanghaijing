import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { BODY_HEIGHT_PX, createStackTracker, floaterOffset, floaterOriginY, overheadTopPx, staggerPlates, uiScaleFor } from "./overhead-layout";

const cfg = config.damageNumbers;

describe("伤害数字起点在名字与血条之上", () => {
  it("名字顶部在血条顶部之上", () => {
    expect(overheadTopPx()).toBeLessThan(-config.hpBarHeightPx);
  });

  it("起点 y（数字底边）高于名字顶部", () => {
    const footY = 200;
    expect(floaterOriginY(footY)).toBeLessThan(footY + overheadTopPx());
  });
});

describe("头顶名字与数字按屏幕像素固定大小", () => {
  it("界面系数是世界缩放的倒数：世界放大 2 倍，头顶内容缩 0.5 抵消", () => {
    expect(uiScaleFor(2)).toBeCloseTo(0.5, 9);
    expect(uiScaleFor(0.75)).toBeCloseTo(1 / 0.75, 9);
    expect(uiScaleFor(0)).toBe(1);
  });

  it("头顶内容在身体顶部之上的高度随界面系数缩放，身体高度不变", () => {
    const foot = 300;
    const bodyTop = foot - BODY_HEIGHT_PX;
    const k1 = bodyTop - floaterOriginY(foot, 1);
    const kHalf = bodyTop - floaterOriginY(foot, 0.5);
    expect(kHalf).toBeCloseTo(k1 / 2, 9);
  });
});

describe("同一目标连续数字错开", () => {
  it("序号 0 到 5 的位置两两错开至少一个步长", () => {
    const pts = Array.from({ length: 6 }, (_, i) => floaterOffset(i));
    for (let i = 0; i < pts.length; i += 1) {
      for (let j = i + 1; j < pts.length; j += 1) {
        const a = pts[i];
        const b = pts[j];
        if (!a || !b) throw new Error("missing point");
        const apartX = Math.abs(a.dx - b.dx) >= cfg.stackStepXPx;
        const apartY = Math.abs(a.dy - b.dy) >= cfg.stackStepYPx;
        expect(apartX || apartY, `${i} 与 ${j} 重叠`).toBe(true);
      }
    }
  });

  it("序号 0 不偏移，后续数字只往上（不压回名字）", () => {
    expect(floaterOffset(0)).toEqual({ dx: 0, dy: 0 });
    for (let i = 1; i < 6; i += 1) expect(floaterOffset(i).dy).toBeLessThan(0);
  });
});

describe("序号跟踪器", () => {
  it("窗口内同一目标递增，换目标各自从 0 开始，超窗口重置", () => {
    const tr = createStackTracker(cfg.stackWindowMs);
    expect(tr.next(1n, 0)).toBe(0);
    expect(tr.next(1n, 100)).toBe(1);
    expect(tr.next(2n, 100)).toBe(0);
    expect(tr.next(1n, 100 + cfg.stackWindowMs + 1)).toBe(0);
  });
});

describe("数字起点按目标实际身高（P1-C19 验收：角色头上的数字压在名字上）", () => {
  it("身体更高（精灵比 1.75 米高）时，起点同样抬高，仍在该身高的名字顶部之上", () => {
    const tall = BODY_HEIGHT_PX + 20;
    const base = floaterOriginY(500, 1);
    const raised = floaterOriginY(500, 1, tall);
    expect(base - raised).toBeCloseTo(20, 6);
    // 名字顶部（按该身高）相对脚底：-(tall) + (overheadTop + BODY) ；数字底边在它之上
    const nameTop = 500 - tall + (overheadTopPx() + BODY_HEIGHT_PX);
    expect(raised).toBeLessThan(nameTop);
  });
});

describe("头顶名字条错开（贴身打怪时角色与怪的名字条重叠，总指挥 2026-12-02）", () => {
  const W = config.plateWidthPx;
  const H = config.plateHeightPx;
  const plate = (id: bigint, x: number, y: number, priority: number) => ({ id, x, y, priority });

  it("互不重叠时都不动", () => {
    const out = staggerPlates([plate(1n, 0, 0, 1), plate(2n, W * 2, 0, 2)], 1);
    expect(out.get(1n)).toBe(0);
    expect(out.get(2n)).toBe(0);
  });

  it("投影过近时优先级低的往上错开一个名字条高，优先级高的（选中目标）留在原位", () => {
    const out = staggerPlates([plate(1n, 0, 0, 2), plate(7n, 4, 2, 0)], 1);
    expect(out.get(7n)).toBe(0);
    expect(out.get(1n)).toBeLessThan(0);
    // 错开后两条不再重叠：上面那条的底边不低于下面那条的顶边。
    expect(0 + (out.get(1n) ?? 0) + H).toBeLessThanOrEqual(2);
  });

  it("三条叠在一起依次往上错开，每条都不与已放好的重叠", () => {
    const out = staggerPlates([plate(1n, 0, 0, 1), plate(2n, 0, 0, 2), plate(3n, 0, 0, 3)], 1);
    const ys = [1n, 2n, 3n].map((id) => out.get(id) ?? 0).sort((a, b) => a - b);
    expect(ys[1]! - ys[0]!).toBeGreaterThanOrEqual(H);
    expect(ys[2]! - ys[1]!).toBeGreaterThanOrEqual(H);
  });

  it("界面系数：名字条按屏幕像素固定大小，世界像素里的尺寸与错开量乘界面系数", () => {
    const out = staggerPlates([plate(1n, 0, 0, 1), plate(2n, 0, 0, 2)], 0.5);
    expect(out.get(2n)).toBeCloseTo(-H * 0.5, 6);
  });
});
