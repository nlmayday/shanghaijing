import { describe, expect, it } from "vitest";
import { isUrgent, protectLeftS, secondsLeft, type LootDrop } from "../../app/panels/loot/loot-model";
import config from "../render-config.json";
import { worldToScreen } from "../projection";
import { beamHeightPx, groundLootOf, hoveredLoot, lootInfoVisible, lootLabelOf, stackLootLabels, visibleGroundLoot, type GroundLoot } from "./loot-labels";

const NOW = 2_000_000;
const WARN = 30_000;

const drop = (dropId: string, over: Partial<GroundLoot> = {}): GroundLoot => ({
  dropId,
  name: `n-${dropId}`,
  quality: "ling",
  category: "equipment",
  count: 1,
  bound: false,
  owner: "self",
  protectUntilMs: NOW + 15_000,
  expiresAtMs: NOW + 90_000,
  highValue: false,
  riskSoul: false,
  xM: 10,
  yM: 10,
  ...over,
});

describe("地面掉落的品阶：光柱高度（不只靠颜色）", () => {
  it("高度取 render-config 的 loot.beamHeightPx，品阶越高越高", () => {
    const order = ["fan", "ling", "bao", "xian", "shen"] as const;
    const heights = order.map((q) => beamHeightPx(q));
    expect(heights).toEqual(order.map((q) => config.loot.beamHeightPx[q]));
    for (let i = 1; i < heights.length; i += 1) expect(heights[i]).toBeGreaterThan(heights[i - 1] ?? Infinity);
  });
});

describe("地面掉落的标签：名称、归属标记、保护剩余、总剩余", () => {
  it("自己的：归属标记 self，保护与总剩余按绝对到期时刻向上取整", () => {
    expect(lootLabelOf(drop("a"), NOW + 500, WARN)).toEqual({ name: "n-a", quality: "ling", owner: "self", protectLeftS: 15, totalLeftS: 90, urgent: false });
  });

  it("保护过期或没有保护时 protectLeftS 为 null（只显示总剩余）", () => {
    expect(lootLabelOf(drop("a", { protectUntilMs: NOW - 1 }), NOW, WARN).protectLeftS).toBeNull();
    expect(lootLabelOf(drop("a", { owner: "none", protectUntilMs: null }), NOW, WARN)).toMatchObject({ owner: "none", protectLeftS: null });
  });

  it("他人的保护中掉落：归属标记 other", () => {
    expect(lootLabelOf(drop("a", { owner: "other" }), NOW, WARN)).toMatchObject({ owner: "other", protectLeftS: 15 });
  });

  it("提前量优先按服务端逐件下发的值", () => {
    expect(lootLabelOf(drop("a", { highValue: true, expiresAtMs: NOW + 50_000, warnLeadMs: 60_000 }), NOW, WARN).urgent).toBe(true);
  });

  it("自己的高价值物到期前 30 秒标为紧急", () => {
    expect(lootLabelOf(drop("a", { highValue: true, expiresAtMs: NOW + 20_000 }), NOW, WARN).urgent).toBe(true);
  });
});

describe("可见性", () => {
  it("到期的不画；其余按脚底屏幕 y 由远到近排（近的盖在上面）", () => {
    // 镜头在西南：x + y 越小离镜头越近（屏幕越靠下）。
    const list = visibleGroundLoot([drop("near", { xM: 2, yM: 2 }), drop("gone", { expiresAtMs: NOW }), drop("far", { xM: 12, yM: 12 })], NOW);
    expect(list.map((d) => d.dropId)).toEqual(["far", "near"]);
  });

  it("世界坐标与掉落事实拼成 GroundLoot", () => {
    const fact: LootDrop = { ...drop("x") };
    expect(groundLootOf(fact, { x: 3, y: 4 })).toMatchObject({ dropId: "x", xM: 3, yM: 4 });
  });
});

describe("标签错开：挨得近的掉落标签不叠在一起", () => {
  it("同一点的两件：后一件往上抬一个标签高；离得远的不动", () => {
    const h = config.loot.labelBoxHeightPx;
    const offsets = stackLootLabels(
      [
        { id: "a", sx: 100, sy: 200 },
        { id: "b", sx: 104, sy: 200 },
        { id: "c", sx: 600, sy: 200 },
      ],
      1,
    );
    expect(offsets.get("a")).toBe(0);
    expect(offsets.get("b")).toBe(-h);
    expect(offsets.get("c")).toBe(0);
  });

  it("界面系数缩放标签框（屏幕大小固定）", () => {
    const h = config.loot.labelBoxHeightPx;
    const offsets = stackLootLabels(
      [
        { id: "a", sx: 0, sy: 0 },
        { id: "b", sx: 0, sy: 0 },
      ],
      0.5,
    );
    expect(offsets.get("b")).toBe(-h * 0.5);
  });
});

describe("与拾取列表同一口径（世界分包不引用拾取列表的运行时代码，倒计时各算一份）", () => {
  it("保护剩余、总剩余、紧急在每个时刻都与 loot-model 一致", () => {
    const d = drop("a", { highValue: true, expiresAtMs: NOW + 40_000 });
    for (let t = NOW - 1000; t <= NOW + 41_000; t += 250) {
      const l = lootLabelOf(d, t, WARN);
      expect(l.protectLeftS ?? 0, String(t)).toBe(protectLeftS(d, t));
      expect(l.totalLeftS, String(t)).toBe(secondsLeft(d.expiresAtMs, t));
      expect(l.urgent, String(t)).toBe(isUrgent(d, t, WARN));
    }
  });
});

// 总指挥意见（P2-C13）：名称常显且不小于 14 号；第二行（归属、保护、剩余）平时不显示，
// 只在鼠标悬停、选中，或物品属于自己且快到期时显示。
describe("第二行的显示条件", () => {
  it("平时不显示；悬停或选中时显示", () => {
    const l = lootLabelOf(drop("a"), NOW, WARN);
    expect(lootInfoVisible(l, false)).toBe(false);
    expect(lootInfoVisible(l, true)).toBe(true);
  });

  it("自己的高价值物快到期：不悬停也显示", () => {
    const l = lootLabelOf(drop("a", { highValue: true, expiresAtMs: NOW + 10_000 }), NOW, WARN);
    expect(lootInfoVisible(l, false)).toBe(true);
  });

  it("名称与第二行的字号按屏幕像素不小于 14", () => {
    expect(config.loot.nameFontPx).toBeGreaterThanOrEqual(14);
    expect(config.loot.infoFontPx).toBeGreaterThanOrEqual(14);
  });
});

describe("鼠标悬停在哪件掉落上", () => {
  it("指针落在光柱与标签那一竖条里算悬停；离开为 null；重叠时取近的（后画的）", () => {
    const a = drop("a", { xM: 10, yM: 10 });
    const b = drop("b", { xM: 30, yM: 30 });
    const foot = worldToScreen({ x: 10, y: 10 });
    expect(hoveredLoot([a, b], { sx: foot.sx, sy: foot.sy - 5 }, 1, NOW)).toBe("a");
    expect(hoveredLoot([a, b], { sx: foot.sx + 500, sy: foot.sy }, 1, NOW)).toBeNull();
    expect(hoveredLoot([a, b], null, 1, NOW)).toBeNull();
    const near = drop("near", { xM: 9.9, yM: 9.9 });
    expect(hoveredLoot([a, near], { sx: foot.sx, sy: foot.sy - 5 }, 1, NOW)).toBe("near");
  });
});

describe("专属掉落的世界标签", () => {
  it("不写保护倒计时（不会转公开）", () => {
    expect(lootLabelOf(drop("a", { personal: true, owner: "other" }), NOW, WARN).protectLeftS).toBeNull();
  });
});
