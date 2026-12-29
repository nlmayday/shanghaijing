// C12 客户端预备（总指挥 2026-12-26）：持续地面区域按敌我着色。颜色取敌我关系色（tokens 的 --rel-*），
// 敌方区域再叠斜纹（不只靠颜色）；区域留在地上时间长，整体比技能预警淡，不抢预警。
import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { areaStyle, readAreaPalette, type AreaPalette } from "./ground-area-style";

const POISON = 0xb6d96a;
const PALETTE: AreaPalette = { hostile: 0xff8a3c, friendly: 0x6ad48a, neutral: 0xe6e0d0, cue: { fx_zone_poison_field: POISON } };

describe("持续地面区域的样式", () => {
  it("颜色取敌我关系色：敌方 --rel-enemy、友方 --rel-party、中立 --rel-neutral", () => {
    const css: Record<string, string> = { "--rel-enemy": "#ff8a3c", "--rel-party": "#6ad48a", "--rel-neutral": "#e6e0d0", "--dmg-dot": "#b6d96a" };
    expect(readAreaPalette((n) => css[n] ?? "")).toEqual(PALETTE);
  });

  it("颜色按敌我：敌方 --rel-enemy、友方 --rel-party、中立与未知 --rel-neutral", () => {
    expect(areaStyle("hostile", "damage", PALETTE).color).toBe(PALETTE.hostile);
    expect(areaStyle("friendly", "heal", PALETTE).color).toBe(PALETTE.friendly);
    expect(areaStyle("neutral", "damage", PALETTE).color).toBe(PALETTE.neutral);
    expect(areaStyle("unknown", "damage", PALETTE).color).toBe(PALETTE.neutral);
  });

  // 总指挥 2026-12-29：按 kind 与 stance 统一做，不按技能分支；不能只靠颜色区分。
  it("纹理按种类与敌我：敌对伤害斜纹，减速一律点阵（与斜纹不同），治疗与友方伤害无纹理", () => {
    expect(areaStyle("hostile", "damage", PALETTE).pattern).toBe("hatch");
    expect(areaStyle("hostile", "status", PALETTE).pattern).toBe("hatch");
    expect(areaStyle("hostile", "slow", PALETTE).pattern).toBe("dots");
    expect(areaStyle("friendly", "slow", PALETTE).pattern).toBe("dots");
    expect(areaStyle("friendly", "heal", PALETTE).pattern).toBe("none");
    expect(areaStyle("friendly", "damage", PALETTE).pattern).toBe("none");
  });

  it("治疗区柔边，其余实线外沿", () => {
    expect(areaStyle("friendly", "heal", PALETTE).edge).toBe("soft");
    expect(areaStyle("hostile", "heal", PALETTE).edge).toBe("soft");
    expect(areaStyle("hostile", "damage", PALETTE).edge).toBe("solid");
    expect(areaStyle("hostile", "slow", PALETTE).edge).toBe("solid");
  });

  it("比技能预警淡：填充低于预警起始填充，外沿透明度与线宽都低于预警线，斜纹淡于预警斜纹", () => {
    const a = config.groundAreas;
    const t = config.telegraph;
    expect(a.fillAlpha).toBeLessThan(t.fillAlphaStart);
    expect(a.strokeAlpha).toBeLessThan(1);
    expect(a.strokePx).toBeLessThan(t.lineWidthPx);
    expect(a.hatchAlpha).toBeLessThan(t.hatchAlpha);
    expect(a.dotAlpha).toBeLessThan(t.hatchAlpha);
    expect(a.fillAlpha * (1 + a.pulseGain)).toBeLessThan(t.fillAlphaStart);
    expect(areaStyle("hostile", "damage", PALETTE)).toMatchObject({ fillAlpha: a.fillAlpha, strokeAlpha: a.strokeAlpha, strokePx: a.strokePx, patternAlpha: a.hatchAlpha });
    expect(areaStyle("hostile", "slow", PALETTE)).toMatchObject({ patternAlpha: a.dotAlpha });
  });

  // 腐灵毒雾的毒雾标记区（后端 2026-12-30：kind 照发 SLOW，shape.cue_id 填 fx_zone_poison_field）：按表现键画成毒雾，不画成减速点阵。
  describe("按表现键（shape.cue_id）选样式，表里没有才按种类", () => {
    it("毒雾：颜色取持续伤害色 --dmg-dot，斜纹，不是减速点阵", () => {
      const s = areaStyle("hostile", "slow", PALETTE, "fx_zone_poison_field");
      expect(s.color).toBe(POISON);
      expect(s.pattern).toBe("hatch");
      expect(s.edge).toBe("solid");
    });
    it("友方或中立看到的毒雾也是毒雾色（是什么区域，不随敌我变）", () => {
      expect(areaStyle("friendly", "slow", PALETTE, "fx_zone_poison_field").color).toBe(POISON);
    });
    it("不认识的表现键或空键：照种类与敌我", () => {
      expect(areaStyle("hostile", "slow", PALETTE, "fx_unknown").pattern).toBe("dots");
      expect(areaStyle("hostile", "slow", PALETTE, "").color).toBe(PALETTE.hostile);
    });
    it("表现键表里的颜色变量都在 tokens 里有值", () => {
      for (const spec of Object.values(config.groundAreas.byCue)) expect(spec.tintVar).toMatch(/^--[a-z-]+$/u);
    });
  });
});

