// @vitest-environment jsdom
// 物品悬停提示（P2-C02 接线）：堆叠提示、五种状态、跟随光标的位置夹取、显示格式（千分比、毫秒、出售价）。
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { rid } from "../assets/manifest";
import { t } from "../i18n";
import { ti } from "../i18n/item-tip";
import { ItemHoverTip, ItemTipCard, placeAtCursor, type ItemTip } from "./ItemHoverTip";
import { ItemTooltip, type ItemDetailView } from "./ItemTooltip";
import { bpsPercentText, effectText, msSecondsText, sellText } from "./item-format";
import { StackTooltip, type StackDetailView } from "./StackTooltip";

afterEach(cleanup);

const POTION: StackDetailView = { name: "一阶归血散", quality: "fan", categoryText: "消耗品", amount: 12, bound: true, cooldownGroupText: "药品" };

const SWORD: ItemDetailView = {
  name: "月痕青锋",
  quality: "ling",
  baseStats: [{ label: "攻击", value: "24" }],
  affixes: [{ label: "暴击率", tierText: "T2" }],
  sourceText: "野外掉落",
  bound: true,
};

describe("显示格式（只换单位，不算数值）", () => {
  it("万分比显示成百分数：÷100，整数运算，去掉末尾的 0", () => {
    expect(bpsPercentText(300)).toBe("3%");
    expect(bpsPercentText(425)).toBe("4.25%");
    expect(bpsPercentText(0)).toBe("0%");
    expect(bpsPercentText(10_000)).toBe("100%");
  });

  it("药品效果一句话：间隔与持续 ÷1000 成秒，每跳万分比 ÷100 成百分数，不算总量", () => {
    expect(effectText({ resourceText: "生命", amountBpsPerTick: 300, tickMs: 1000, durationMs: 5000 })).toBe(ti("loc.ui.item_tip.effect_text", { tick: "1", resource: "生命", pct: "3", duration: "5" }));
    expect(effectText({ resourceText: "生命", amountBpsPerTick: 300 })).toBeNull();
    expect(effectText({ summaryText: "解毒" })).toBe("解毒");
    expect(effectText({ resourceText: "生命", amountFlat: 120, tickMs: 1000, durationMs: 5000 })).toBe(ti("loc.ui.item_tip.effect_text_flat", { tick: "1", resource: "生命", amount: 120, duration: "5" }));
  });

  it("数字和单位之间是不换行空格：提示框窄时“秒”不会单独折到下一行（界面盘点 2026-12-25）", () => {
    const text = effectText({ resourceText: "生命", amountBpsPerTick: 300, tickMs: 1000, durationMs: 5000 }) ?? "";
    expect(text).toContain("，持续\u00a05\u00a0秒");
    // 普通空格会成为折行点（“持续 | 5 秒”）；只留逗号后一个折行点（实机复查 2026-12-25）。
    expect(text).not.toContain(" ");
    expect(ti("loc.ui.item_tip.seconds", { s: "30" })).toBe("30\u00a0秒");
  });

  it("毫秒显示成秒：÷1000，去掉末尾的 0", () => {
    expect(msSecondsText(1500)).toBe(ti("loc.ui.item_tip.seconds", { s: "1.5" }));
    expect(msSecondsText(30_000)).toBe(ti("loc.ui.item_tip.seconds", { s: "30" }));
    expect(msSecondsText(250)).toBe(ti("loc.ui.item_tip.seconds", { s: "0.25" }));
  });

  it("出售：有单价写单价，不可出售写“不可出售”", () => {
    expect(sellText({ kind: "price", amount: 12n })).toBe(ti("loc.ui.item_tip.sell_price", { amount: 12n }));
    expect(sellText({ kind: "not_sellable" })).toBe(ti("loc.ui.item_tip.not_sellable"));
  });
});

describe("堆叠提示（材料、药品、任务物品）", () => {
  it("显示名称、品阶、品类、数量、绑定与冷却组", () => {
    render(<StackTooltip view="ready" stack={POTION} />);
    const tip = screen.getByRole("group", { name: POTION.name });
    expect(tip.textContent).toContain(POTION.name);
    expect(tip.textContent).toContain(t("loc.ui.quality.fan"));
    expect(tip.textContent).toContain("消耗品");
    expect(tip.textContent).toContain("12");
    expect(tip.textContent).toContain(t("loc.ui.item_tip.bound"));
    expect(tip.textContent).toContain("药品");
  });

  it("服务端还没给的堆叠上限、售价、说明、效果、冷却时长：一行都不画，也不写占位数", () => {
    render(<StackTooltip view="ready" stack={POTION} />);
    const tip = screen.getByRole("group", { name: POTION.name });
    for (const row of ["stack_max", "sell", "desc", "effect", "cooldown"]) {
      expect(tip.querySelector(`[data-row='${row}']`), row).toBeNull();
    }
    expect(tip.textContent).not.toContain(ti("loc.ui.item_tip.row.stack_max"));
    expect(tip.textContent).not.toContain(ti("loc.ui.item_tip.row.sell"));
  });

  it("给了的可选行才画：堆叠上限、不可出售、说明、效果与持续、冷却", () => {
    const full: StackDetailView = {
      ...POTION,
      stackMax: 99,
      sell: { kind: "not_sellable" },
      descriptionText: "止血回气",
      useEffect: { resourceText: "生命", amountBpsPerTick: 400, durationMs: 5000, tickMs: 1000 },
      cooldownMs: 30_000,
    };
    render(<StackTooltip view="ready" stack={full} />);
    const tip = screen.getByRole("group", { name: POTION.name });
    expect(tip.querySelector("[data-row='stack_max']")?.textContent).toContain("99");
    expect(tip.querySelector("[data-row='sell']")?.textContent).toContain(ti("loc.ui.item_tip.not_sellable"));
    expect(tip.querySelector("[data-row='desc']")?.textContent).toContain("止血回气");
    expect(tip.querySelector("[data-row='effect']")?.textContent).toContain(ti("loc.ui.item_tip.effect_text", { tick: "1", resource: "生命", pct: "4", duration: "5" }));
    expect(tip.querySelector("[data-row='cooldown']")?.textContent).toContain(msSecondsText(30_000));
  });

  it("没有品阶（模板未录入）时不写品阶", () => {
    render(<StackTooltip view="ready" stack={{ ...POTION, quality: null }} />);
    expect(screen.getByRole("group", { name: POTION.name }).textContent).not.toContain(t("loc.ui.quality.fan"));
  });
});

describe("提示的五种状态都有（加载、空、正常、错误、禁用）", () => {
  const states = [
    { view: "loading" as const },
    { view: "empty" as const, emptyText: "" },
    { view: "error" as const, errorText: "读取失败" },
    { view: "disabled" as const, disabledReason: "已上架" },
  ];

  it.each(states)("装备提示 $view", (s) => {
    const { container } = render(<ItemTooltip {...s} />);
    expect(container.querySelector(`.ui-item-tip[data-state='${s.view}']`)).not.toBeNull();
  });

  it.each(states)("堆叠提示 $view", (s) => {
    const { container } = render(<StackTooltip {...s} />);
    expect(container.querySelector(`.ui-item-tip[data-state='${s.view}']`)).not.toBeNull();
  });

  it("正常态：装备与堆叠都标 ready", () => {
    const { container } = render(
      <>
        <ItemTooltip view="ready" item={SWORD} />
        <StackTooltip view="ready" stack={POTION} />
      </>,
    );
    expect(container.querySelectorAll(".ui-item-tip[data-state='ready']")).toHaveLength(2);
  });

  it("空态没给文字时写默认的“没有物品信息”；错误与禁用写原因", () => {
    render(<StackTooltip view="empty" emptyText="" />);
    expect(screen.getByText(t("loc.ui.item_tip.empty"))).toBeTruthy();
    cleanup();
    render(<StackTooltip view="disabled" disabledReason="已上架" />);
    expect(screen.getByText("已上架")).toBeTruthy();
  });
});

describe("跟随光标的提示框位置", () => {
  const view = { width: 1280, height: 720 };
  const tip = { width: 200, height: 300 };

  it("默认在光标右下", () => {
    expect(placeAtCursor({ x: 100, y: 100 }, tip, view, 8)).toEqual({ left: 108, top: 108 });
  });

  it("右边放不下翻到光标左边；下面放不下往上推，始终留在视口里", () => {
    const p = placeAtCursor({ x: 1200, y: 700 }, tip, view, 8);
    expect(p.left).toBe(1200 - 8 - 200);
    expect(p.top).toBe(720 - 8 - 300);
  });

  it("比视口还大时贴左上边距", () => {
    expect(placeAtCursor({ x: 10, y: 10 }, { width: 2000, height: 2000 }, view, 8)).toEqual({ left: 8, top: 8 });
  });
});

describe("一个悬停提示组件给所有物品格用", () => {
  const equipTip: ItemTip = { kind: "equipment", detail: SWORD, compare: [{ label: "攻击", delta: 6, unit: "flat" }] };

  it("鼠标移上去出现提示，移开消失", () => {
    render(
      <ItemHoverTip tip={equipTip}>
        <button type="button">cell</button>
      </ItemHoverTip>,
    );
    expect(screen.queryByRole("tooltip")).toBeNull();
    fireEvent.pointerEnter(screen.getByRole("button"), { clientX: 50, clientY: 60 });
    const tip = screen.getByRole("tooltip");
    expect(tip.textContent).toContain("月痕青锋");
    expect(tip.textContent).toContain("24");
    fireEvent.pointerLeave(screen.getByRole("button"));
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  // 巡检 2026-12-29：窗口面板带 backdrop-filter，成了固定定位的参照并按溢出裁剪，提示框在 1920 偏到屏幕左边、1280 被窗口切掉。
  it("提示框挂到页面顶层（不在窗口里），用 HUD 同一套设计单位，已按视口放好", () => {
    render(
      <div className="ui-panel">
        <ItemHoverTip tip={equipTip}>
          <button type="button">cell</button>
        </ItemHoverTip>
      </div>,
    );
    fireEvent.pointerEnter(screen.getByRole("button"), { clientX: 50, clientY: 60 });
    const tip = screen.getByRole("tooltip");
    expect(tip.parentElement).toBe(document.body);
    expect(tip.closest(".ui-panel")).toBeNull();
    expect(tip.getAttribute("data-viewport")).toBe("hud-pc");
    // 位置计算见 placeAtCursor 的用例（jsdom 的指针事件不带 clientX）；这里只看已按视口放好。
    expect(tip.getAttribute("data-placed")).toBe("true");
  });

  it("没有提示内容时不出现", () => {
    render(
      <ItemHoverTip tip={null}>
        <button type="button">cell</button>
      </ItemHoverTip>,
    );
    fireEvent.pointerEnter(screen.getByRole("button"), { clientX: 50, clientY: 60 });
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("装备带对比时，提示里接着画对比面板（差值来自服务端属性相减）", () => {
    render(<ItemTipCard tip={equipTip} />);
    expect(screen.getByRole("region", { name: t("loc.ui.compare.title") }).textContent).toContain("+6");
  });

  it("对比各项都为 0 时写“两件属性相同”", () => {
    render(<ItemTipCard tip={{ ...equipTip, compare: [{ label: "攻击", delta: 0, unit: "flat" }] }} />);
    expect(screen.getByText(t("loc.ui.compare.equal"))).toBeTruthy();
  });

  it("堆叠提示走同一个组件", () => {
    render(<ItemTipCard tip={{ kind: "stack", detail: POTION }} />);
    expect(screen.getByRole("group", { name: POTION.name })).toBeTruthy();
  });
});

describe("提示头部的物品图标（界面盘点 2026-12-25：提示没有物品图标）", () => {
  const ICON = rid("ICN_ITEM_HPPOT_DEFAULT_ICON_V001");
  it("装备提示：给了图标就画在名称左边", () => {
    render(<ItemTooltip view="ready" item={{ ...SWORD, iconId: ICON }} />);
    expect(screen.getByTestId("item-tip-icon")).toBeTruthy();
  });
  it("堆叠提示：给了图标就画在名称左边", () => {
    render(<StackTooltip view="ready" stack={{ ...POTION, iconId: ICON }} />);
    expect(screen.getByTestId("item-tip-icon")).toBeTruthy();
  });
  it("没给图标不留空位", () => {
    render(<StackTooltip view="ready" stack={POTION} />);
    expect(screen.queryByTestId("item-tip-icon")).toBeNull();
  });
});
