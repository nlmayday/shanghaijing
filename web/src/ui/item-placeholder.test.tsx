// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { t } from "../i18n";
import { rid } from "../assets/manifest";
import { ItemSlot } from "./ItemSlot";

afterEach(cleanup);

const glyph = (): HTMLElement | null => screen.getByRole("button").querySelector("[data-placeholder]");

describe("物品图标占位（总指挥 2026-12-14）", () => {
  it("没有图标时画类别字，品阶色边框、品阶标记与数量照常", () => {
    render(<ItemSlot view="ready" item={{ name: "玄铁剑", quality: "ling", count: 3 }} placeholder={{ category: "equipment", name: "玄铁剑" }} />);
    const slot = screen.getByRole("button");
    expect(glyph()?.textContent).toBe(t("loc.ui.item.glyph.equipment"));
    expect(slot.style.getPropertyValue("--slot-color")).toBe("var(--q-ling)");
    expect(slot.querySelector("[data-mark='quality']")).not.toBeNull();
    expect(slot.querySelector(".ui-slot__count")?.textContent).toBe("3");
  });

  it("四个类别各用文案表里的字", () => {
    const cases = [
      ["equipment", "装"],
      ["material", "材"],
      ["consumable", "药"],
      ["soul", "魂"],
    ] as const;
    for (const [category, expected] of cases) {
      const { unmount } = render(<ItemSlot view="ready" item={{ name: "某物", quality: "fan" }} placeholder={{ category, name: "某物" }} />);
      expect(glyph()?.textContent, category).toBe(expected);
      unmount();
    }
  });

  it("类别未知时用名称的第一个字", () => {
    render(<ItemSlot view="ready" item={{ name: "回春丹", quality: "fan" }} placeholder={{ name: "回春丹" }} />);
    expect(glyph()?.textContent).toBe("回");
  });

  it("给了图标就只显示图标，不画占位", () => {
    render(<ItemSlot view="ready" item={{ name: "玄铁剑", quality: "ling" }} icon={<img alt="" />} placeholder={{ category: "equipment", name: "玄铁剑" }} />);
    expect(glyph()).toBeNull();
    expect(screen.getByRole("button").querySelector(".ui-slot__icon")).not.toBeNull();
  });

  it("不可操作的格同样画占位；空格不画", () => {
    const { unmount } = render(<ItemSlot view="disabled" disabledReason="x" item={{ name: "妖兽骨", quality: "fan" }} placeholder={{ category: "material", name: "妖兽骨" }} />);
    expect(glyph()?.textContent).toBe("材");
    unmount();
    render(<ItemSlot view="empty" />);
    expect(glyph()).toBeNull();
  });

  // 后端 2a0b1a00 起有图标 ID；图还没加载好或清单里没有时，格子仍画占位字，不显示资源 ID 前缀。
  it("给 iconId 时图未就绪也画占位字", () => {
    render(<ItemSlot view="ready" item={{ name: "青石砂", quality: "fan", count: 3 }} iconId={rid("MAT_QINGSHISHA_DEFAULT_ICON_V001")} placeholder={{ category: "material", name: "青石砂" }} />);
    expect(screen.getByRole("button").querySelector(".ui-icon")).not.toBeNull();
    expect(glyph()?.textContent).toBe("材");
    expect(screen.getByRole("button").textContent).not.toContain("MAT");
  });
});
