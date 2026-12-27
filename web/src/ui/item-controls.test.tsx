// @vitest-environment jsdom
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { t } from "../i18n";
import { ti } from "../i18n/item-tip";
import { ComparePanel } from "./ComparePanel";
import { ItemSlot } from "./ItemSlot";
import { ItemTooltip, type ItemDetailView } from "./ItemTooltip";

afterEach(cleanup);

const LONG_NAME = "九天玄冥太虚无极混元一气紫霄神雷破军斩魔剑";

describe("物品格角标（P2-C02）", () => {
  it("绑定、锁定、待处理、新获得各有角标，并进无障碍名称", () => {
    render(<ItemSlot view="ready" item={{ name: "玄铁剑", quality: "ling", bound: true, locked: true, pending: true, isNew: true }} />);
    const slot = screen.getByRole("button");
    for (const badge of ["bound", "locked", "pending", "new"]) {
      expect(slot.querySelector(`[data-badge='${badge}']`), badge).toBeTruthy();
    }
    const label = slot.getAttribute("aria-label") ?? "";
    expect(label).toMatch(/灵品/u);
    expect(label).toMatch(/待处理/u);
    expect(label).toMatch(/新获得/u);
  });

  it("三个标记同时出现也少遮图标：只有“绑”是文字角标；“新”是角上小圆点；“待处理”是格子状态（虚线边框加灰色遮罩与小标记）", () => {
    render(<ItemSlot view="ready" item={{ name: "玄铁剑", quality: "ling", bound: true, pending: true, isNew: true }} />);
    const slot = screen.getByRole("button");
    const texts = [...slot.querySelectorAll(".ui-slot__badge")].map((b) => b.textContent);
    expect(texts).toEqual(["绑"]);
    const dot = slot.querySelector("[data-badge='new']");
    expect(dot?.classList.contains("ui-slot__dot")).toBe(true);
    expect(dot?.textContent).toBe("");
    expect(slot.getAttribute("data-pending")).toBe("true");
    expect(slot.querySelector("[data-badge='pending']")?.textContent).toBe("");
  });

  it("冷却中（药品共享冷却，P2-C12）：格上转圈遮罩加剩余秒数（向上取整），进无障碍名称；冷却结束不画", () => {
    const { rerender } = render(<ItemSlot view="ready" item={{ name: "一阶归血散", quality: null, cooldown: { leftMs: 12300, totalMs: 30000 } }} />);
    const slot = screen.getByRole("button");
    const cd = slot.querySelector("[data-badge='cooldown']") as HTMLElement | null;
    expect(cd?.textContent).toBe("13");
    expect(cd?.style.getPropertyValue("--cd")).toBe("0.41");
    expect(slot.getAttribute("aria-label")).toContain(t("loc.ui.item.cooldown", { seconds: 13 }));
    rerender(<ItemSlot view="ready" item={{ name: "一阶归血散", quality: null }} />);
    expect(screen.getByRole("button").querySelector("[data-badge='cooldown']")).toBeNull();
  });

  it("没有标记时不画角标", () => {
    render(<ItemSlot view="ready" item={{ name: "玄铁剑", quality: "fan" }} />);
    const slot = screen.getByRole("button");
    expect(slot.querySelector("[data-badge]")).toBeNull();
  });

  it("品阶三重表达：颜色、边框纹样、文字", () => {
    render(<ItemSlot view="ready" item={{ name: "玄铁剑", quality: "xian" }} />);
    const slot = screen.getByRole("button");
    expect(slot.style.getPropertyValue("--slot-color")).toBe("var(--q-xian)");
    expect(slot.style.getPropertyValue("--slot-border")).toBe("var(--q-xian-border)");
    expect(slot.getAttribute("aria-label")).toMatch(/仙品/u);
  });

  it("品阶未知（quality 为 null）：不画品阶色框与品阶标记，无障碍名称里也不报品阶", () => {
    render(<ItemSlot view="ready" item={{ name: "未鉴定物品", quality: null }} />);
    const slot = screen.getByRole("button");
    expect(slot.style.getPropertyValue("--slot-color")).toBe("");
    expect(slot.getAttribute("data-quality")).toBeNull();
    expect(slot.querySelector('[data-mark="quality"]')).toBeNull();
    expect(slot.getAttribute("aria-label")).toBe("未鉴定物品");
  });

  it("未鉴定（unnamed）：左上淡灰角标，进无障碍名称", () => {
    render(<ItemSlot view="ready" item={{ name: "未鉴定物品", quality: null, unnamed: true }} />);
    const slot = screen.getByRole("button");
    expect(slot.querySelector('[data-badge="unnamed"]')).not.toBeNull();
    expect(slot.getAttribute("aria-label")).toMatch(/未鉴定$/u);
  });

  it("阶数角标：左上写阿拉伯数字 1–5（总指挥 2026-12-28：“一”像破折号），无障碍名称照写全称“三阶”；没有阶数不画", () => {
    render(<ItemSlot view="ready" item={{ name: "三阶归血散", quality: null, tier: 3 }} />);
    const badge = screen.getByRole("button").querySelector('[data-badge="tier"]');
    expect(badge?.textContent).toBe("3");
    expect(screen.getByRole("button").getAttribute("aria-label")).toMatch(/三阶/u);
    cleanup();
    render(<ItemSlot view="ready" item={{ name: "青石砂", quality: null }} />);
    expect(screen.getByRole("button").querySelector('[data-badge="tier"]')).toBeNull();
  });

  it("长名称不进格子正文；最大数量照常显示在数量叠层里", () => {
    render(<ItemSlot view="ready" item={{ name: LONG_NAME, quality: "shen", count: 9999 }} />);
    const slot = screen.getByRole("button");
    expect(within(slot).queryByText(LONG_NAME)).toBeNull();
    const count = within(slot).getByText("9999");
    expect(count.className).toContain("ui-slot__count");
  });
});

const detail: ItemDetailView = {
  name: LONG_NAME,
  quality: "bao",
  aptitudeText: "上等资质",
  baseStats: [
    { label: "攻击", value: "+144" },
    { label: "命中", value: "36" },
  ],
  affixes: [
    { label: "暴击率", value: "+1.5%", tierText: "三档" },
    { label: "攻击", value: "+12", tierText: "一档" },
  ],
  sourceText: "黑水泽 · 沼影蛟",
  bound: true,
  classText: "青冥剑宗",
  realmText: "炼气四层",
};

describe("物品提示（P2-C02）", () => {
  it("名称、品阶文字、资质档、基础属性、词条与档位、来源、绑定、门派与境界", () => {
    render(<ItemTooltip view="ready" item={detail} />);
    const tip = screen.getByRole("group");
    expect(within(tip).getByText(LONG_NAME)).toBeTruthy();
    expect(within(tip).getByText("宝品")).toBeTruthy();
    expect(within(tip).getByText("上等资质")).toBeTruthy();
    expect(within(tip).getByText("+144")).toBeTruthy();
    expect(within(tip).getByText("暴击率")).toBeTruthy();
    expect(within(tip).getByText("+1.5%")).toBeTruthy();
    expect(within(tip).getByText("三档")).toBeTruthy();
    expect(within(tip).getByText("黑水泽 · 沼影蛟")).toBeTruthy();
    expect(within(tip).getByText("已绑定")).toBeTruthy();
    expect(within(tip).getByText("青冥剑宗")).toBeTruthy();
    expect(within(tip).getByText("炼气四层")).toBeTruthy();
    expect(tip.dataset["quality"]).toBe("bao");
  });

  it("未绑定、没有词条与可选项时照样给出明确文字", () => {
    render(<ItemTooltip view="ready" item={{ ...detail, bound: false, affixes: [], aptitudeText: undefined, classText: undefined, realmText: undefined }} />);
    expect(screen.getByText("未绑定")).toBeTruthy();
    expect(screen.getByText("无词条")).toBeTruthy();
    expect(screen.queryByText("适用门派")).toBeNull();
  });

  it("服务端没给基础属性时不留空的“基础属性”小标题", () => {
    render(<ItemTooltip view="ready" item={{ ...detail, baseStats: [] }} />);
    expect(screen.queryByText("基础属性")).toBeNull();
    expect(screen.getByText("词条")).toBeTruthy();
  });

  it("加载与错误状态", () => {
    const { rerender } = render(<ItemTooltip view="loading" />);
    expect(screen.getByRole("status")).toBeTruthy();
    rerender(<ItemTooltip view="error" errorText="物品信息读取失败" />);
    expect(screen.getByRole("alert").textContent).toContain("物品信息读取失败");
  });
});

describe("对比面板（P2-C02）", () => {
  it("只显示服务端给的逐项差值，正负用符号和文字区分", () => {
    render(
      <ComparePanel
        view="ready"
        recommendation="situational"
        rows={[
          { label: "攻击", delta: 12, unit: "flat" },
          { label: "暴击率", delta: -150, unit: "bps" },
          { label: "命中", delta: 0, unit: "flat" },
        ]}
      />,
    );
    const rows = screen.getAllByRole("listitem");
    expect(rows).toHaveLength(3);
    expect(rows[0]?.textContent).toContain("+12");
    expect(rows[0]?.textContent).toContain("提升");
    expect(rows[0]?.dataset["sign"]).toBe("up");
    expect(rows[1]?.textContent).toContain("−1.5%");
    expect(rows[1]?.textContent).toContain("下降");
    expect(rows[1]?.dataset["sign"]).toBe("down");
    expect(rows[2]?.textContent).toContain("不变");
  });

  it("推荐只有三种文字", () => {
    const labels = { clear: "明确提升", situational: "情景提升", unknown: "无法自动判断" } as const;
    for (const [rec, text] of Object.entries(labels)) {
      const { unmount } = render(<ComparePanel view="ready" recommendation={rec as keyof typeof labels} rows={[{ label: "攻击", delta: 1, unit: "flat" }]} />);
      const tag = document.querySelector("[data-recommendation]") as HTMLElement;
      expect(tag.dataset["recommendation"]).toBe(rec);
      expect(tag.textContent).toContain(text);
      unmount();
    }
  });

  it("没有差值时显示空状态", () => {
    render(<ComparePanel view="ready" recommendation="unknown" rows={[]} />);
    expect(screen.queryAllByRole("listitem")).toHaveLength(0);
    expect(screen.getByText("两件物品没有可比较的差别")).toBeTruthy();
  });
});

describe("物品提示补全字段（UI-EQP-002）", () => {
  it("名字后写强化 +N；部位一行；锁定与测试物品标记", () => {
    render(<ItemTooltip view="ready" item={{ ...detail, enhanceLevel: 3, slotText: "武器", setText: "青冥剑宗", uniqueText: "太虚剑", locked: true, testMarked: true }} />);
    expect(screen.getByTestId("item-tip-enhance").textContent).toBe(ti("loc.ui.item_tip.enhance", { level: 3 }));
    expect(screen.getByText(ti("loc.ui.item_tip.slot")).parentElement?.textContent).toContain("武器");
    expect(screen.getByText(ti("loc.ui.item_tip.set")).parentElement?.textContent).toContain("青冥剑宗");
    expect(screen.getByText(ti("loc.ui.item_tip.unique")).parentElement?.textContent).toContain("太虚剑");
    expect(screen.getByText(ti("loc.ui.item_tip.locked"))).toBeTruthy();
    expect(screen.getByTestId("item-tip-test-marked").textContent).toBe(ti("loc.ui.item_tip.test_marked"));
  });
  it("没给这些字段时都不出现", () => {
    render(<ItemTooltip view="ready" item={detail} />);
    expect(screen.queryByTestId("item-tip-enhance")).toBeNull();
    expect(screen.queryByTestId("item-tip-test-marked")).toBeNull();
    expect(screen.queryByText(ti("loc.ui.item_tip.locked"))).toBeNull();
  });
});
