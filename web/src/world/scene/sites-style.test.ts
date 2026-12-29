// P2-C14（总指挥 2026-12-26）：精英点、妖王场地、区域出口的地面圈不能抢怪物和技能预警的视觉——
// 圈内淡色低于预警起始填充的一半，外沿不透明度与线宽都明显低于预警线。
import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { SITE_COLOR } from "./whitebox";

describe("地点圈亮度低于技能预警", () => {
  const t = config.telegraph;
  it.each(Object.entries(config.sites))("%s", (_kind, s) => {
    expect(s.fillAlpha).toBeLessThanOrEqual(t.fillAlphaStart / 2);
    expect(s.strokeAlpha).toBeLessThanOrEqual(t.hatchAlpha * 0.75);
    expect(s.strokePx).toBeLessThan(t.lineWidthPx);
  });
});

// 总指挥 2026-12-29：精英点是危险提示，圈要一眼认得出——改用风险色（tokens 的 --risk-xuan，经 --world-site-elite），
// 线宽比出口圈粗一档、外沿不淡于出口；仍低于技能预警（上面的用例）。出口圈与妖王场地不变。
describe("精英圈比出口圈醒目", () => {
  it("线宽更粗、外沿与填充不淡于出口圈", () => {
    const { elite, portal } = config.sites;
    expect(elite.strokePx).toBeGreaterThan(portal.strokePx);
    expect(elite.strokeAlpha).toBeGreaterThanOrEqual(portal.strokeAlpha);
    expect(elite.fillAlpha).toBeGreaterThanOrEqual(portal.fillAlpha);
  });

  it("精英圈取风险色调色板键，出口、妖王场地照旧", () => {
    expect(SITE_COLOR).toEqual({ elite: "site-elite", boss: "boss", portal: "portal" });
  });
});
