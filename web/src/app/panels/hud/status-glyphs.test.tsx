// @vitest-environment jsdom
// 状态图标的线性字形（总指挥 2026-12-29）：按服务端下发的效果类别建图标（不按单个技能），资源 ID 走资源清单，
// 清单里有正式图就用图，没有时画这里的 SVG 字形；没有对应字形的类别退到通用增益或减益图标。
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { StatusCategory } from "../../../gen/shj/v1/world_combat_pb";
import { isResourceId } from "../../../assets/manifest";
import { STATUS_GLYPHS, StatusCategoryGlyph, statusGlyphKey, statusIconIdOf } from "./status-glyphs";

// jsdom 环境下 import.meta.url 不是 file: 地址，按 vitest 的工作目录（web/）找配置表。
const statusYaml = readFileSync(resolve(process.cwd(), "../data/config/skill/status.yaml"), "utf8");
const usedCategories = [...new Set([...statusYaml.matchAll(/^\s+category:\s*([A-Z_]+)\s*$/gmu)].map((m) => m[1] ?? ""))];

describe("状态字形", () => {
  it("配置里实际用到的每个类别都有专门的字形", () => {
    expect(usedCategories.length).toBeGreaterThanOrEqual(5);
    for (const name of usedCategories) {
      const category = StatusCategory[name as keyof typeof StatusCategory];
      expect(category, name).toBeDefined();
      expect(statusGlyphKey(category, false), name).toBe(name.toLowerCase());
    }
  });

  it("未分类：按有害与否退到通用减益或增益", () => {
    expect(statusGlyphKey(undefined, true)).toBe("debuff");
    expect(statusGlyphKey(undefined, false)).toBe("buff");
    expect(statusGlyphKey(StatusCategory.UNSPECIFIED, true)).toBe("debuff");
  });

  it("资源 ID 按类别：UI_STATUS<类别>_DEFAULT_ICON_V001，都是合法资源 ID", () => {
    expect(statusIconIdOf(StatusCategory.SLOW, true)).toBe("UI_STATUSSLOW_DEFAULT_ICON_V001");
    expect(statusIconIdOf(StatusCategory.HARD_CC, true)).toBe("UI_STATUSHARDCC_DEFAULT_ICON_V001");
    expect(statusIconIdOf(undefined, false)).toBe("UI_STATUSBUFF_DEFAULT_ICON_V001");
    for (const key of Object.keys(STATUS_GLYPHS)) expect(isResourceId(`UI_STATUS${key.replace(/_/gu, "").toUpperCase()}_DEFAULT_ICON_V001`), key).toBe(true);
  });

  it("字形是只用线条的 SVG（颜色取 currentColor，由 CSS 从 tokens 给）", () => {
    const { container } = render(<StatusCategoryGlyph glyph="slow" />);
    const svg = container.querySelector("svg");
    expect(svg?.getAttribute("data-glyph")).toBe("slow");
    expect(svg?.getAttribute("stroke")).toBe("currentColor");
    expect(svg?.getAttribute("fill")).toBe("none");
    expect(container.innerHTML).not.toMatch(/#[0-9a-f]{3,6}/iu);
  });
});
