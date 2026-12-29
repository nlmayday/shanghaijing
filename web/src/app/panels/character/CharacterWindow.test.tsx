// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { rid } from "../../../assets/manifest";
import { tc } from "../../../i18n/character";
import { CharacterWindow, type CharacterWindowProps } from "./CharacterWindow";
import { EQUIP_SLOTS, type CharacterView } from "./character-model";

afterEach(cleanup);

const VIEW: CharacterView = {
  name: "云游子",
  classId: "qmj",
  realmNode: 3,
  equipped: { weapon: { instanceId: "w1", name: "青锋剑", quality: "bao", bound: true, locked: false, iconId: rid("EQP_EQZJWPNQM_DEFAULT_ICON_V001") } },
  attrs: [
    { id: "attack", effective: 120, cap: null, overflow: 0, unit: "flat" },
    { id: "crit_rate", effective: 3000, cap: 3000, overflow: 450, unit: "bps" },
  ],
};

const open = (over: Partial<CharacterWindowProps> = {}) =>
  render(<CharacterWindow phase="ready" character={VIEW} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} {...over} />);

const root = (): HTMLElement => screen.getByRole("dialog", { name: tc("loc.ui.char.title") });

describe("角色总览 UI-CHAR-001 外壳（P2 界面骨架）", () => {
  it("标明 Screen ID；八个装备槽按固定顺序，各带部位名", () => {
    open();
    expect(root().querySelector("[data-screen='UI-CHAR-001']")).not.toBeNull();
    const slots = screen.getByTestId("char-slots").querySelectorAll("[data-slot]");
    expect([...slots].map((s) => s.getAttribute("data-slot"))).toEqual([...EQUIP_SLOTS]);
    expect(EQUIP_SLOTS).toHaveLength(8);
    expect(screen.getByTestId("char-slots").textContent).toContain(tc("loc.item.slot.weapon"));
  });

  it("左栏：门派半身立绘居中，八个装备槽分列两侧各四个（04_ux/02 §5.2 左列为角色与八装备槽）", () => {
    open();
    const left = screen.getByTestId("char-slots");
    expect(left.querySelector("[data-asset-id='CHR_QMJ_DEFAULT_PORTRAIT_V001']")).not.toBeNull();
    expect(left.querySelectorAll("[data-side='left'] [data-slot]")).toHaveLength(4);
    expect(left.querySelectorAll("[data-side='right'] [data-slot]")).toHaveLength(4);
  });

  // UI 逐屏第 10 条（总指挥 2026-12-30）：空装备格原来只是深色方块，画上该部位的灰色线描剪影（SVG，不用图）；穿了装备的格不画。
  it("空装备格画部位线描剪影，已穿戴的格不画", () => {
    open();
    const slots = screen.getByTestId("char-slots");
    const weapon = slots.querySelector("[data-slot='weapon']") as HTMLElement;
    expect(weapon.querySelector("[data-silhouette]")).toBeNull();
    for (const slot of EQUIP_SLOTS.filter((x) => x !== "weapon")) {
      const sil = slots.querySelector(`[data-slot='${slot}'] svg[data-silhouette]`);
      expect(sil?.getAttribute("data-silhouette"), slot).toBe(slot);
      expect(sil?.querySelector("path")?.getAttribute("d"), slot).toBeTruthy();
    }
  });

  it("已穿戴装备按资源 ID 显示图标，图标的无障碍名是装备名", () => {
    open();
    expect(within(screen.getByTestId("char-slots")).getByRole("img", { name: "青锋剑" })).toBeTruthy();
  });

  // 总指挥 2026-12-26：属性表只显示当前值（写成“856 / 3139”玩家会当成当前值 / 最大值）；本境界上限放到悬停提示里。
  it("属性只显示当前有效值；有上限的悬停提示“本境界上限”；被截断的部分显示为溢出行", () => {
    vi.useFakeTimers();
    try {
      open();
      const crit = screen.getByTestId("char-attr-crit_rate");
      expect(crit.textContent).toContain("30.0%");
      expect(crit.textContent).not.toContain("/");
      fireEvent.pointerEnter(within(crit).getByText("30.0%"));
      act(() => void vi.advanceTimersByTime(2000));
      expect(screen.getByRole("tooltip").textContent).toBe(tc("loc.ui.char.stage_cap", { value: "30.0%" }));
      expect(screen.getByTestId("char-attr-crit_rate-overflow").textContent).toContain("4.5%");
      expect(screen.getByTestId("char-attr-attack").textContent).not.toContain("/");
      expect(screen.queryByTestId("char-attr-attack-overflow")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("攻击是区间时显示“最小–最大”（服务端 ATK_MIN 与 ATK_MAX）", () => {
    open({ character: { ...VIEW, attrs: [{ id: "attack", effective: 42, max: 52, cap: null, overflow: 0, unit: "flat" }] } });
    expect(screen.getByTestId("char-attr-attack").textContent).toContain(tc("loc.ui.char.range", { min: "42", max: "52" }));
  });

  it("属性变化时数值标记升降约 1 秒（总指挥 2026-12-14：升闪绿、降闪红），之后恢复", () => {
    vi.useFakeTimers();
    try {
      const attrs = (min: number, crit: number) => [
        { id: "attack" as const, effective: min, max: min + 10, cap: null, overflow: 0, unit: "flat" as const },
        { id: "crit_rate" as const, effective: crit, cap: null, overflow: 0, unit: "bps" as const },
      ];
      const { rerender } = open({ character: { ...VIEW, attrs: attrs(29, 580) } });
      const value = (id: string) => screen.getByTestId(`char-attr-${id}`).querySelector("dd")!;
      expect(value("attack").dataset["change"]).toBeUndefined();
      rerender(<CharacterWindow phase="ready" character={{ ...VIEW, attrs: attrs(42, 500) }} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} />);
      expect(value("attack").dataset["change"]).toBe("up");
      expect(value("crit_rate").dataset["change"]).toBe("down");
      act(() => vi.advanceTimersByTime(1100));
      expect(value("attack").dataset["change"]).toBeUndefined();
    } finally {
      vi.useRealTimers();
    }
  });

  it("没有装备详情栏（总指挥 2026-12-16：看详情靠悬停提示）；单击装备格只选中", () => {
    open();
    expect(screen.queryByTestId("char-detail")).toBeNull();
    fireEvent.click(within(screen.getByTestId("char-slots")).getByRole("button", { name: /青锋剑/u }));
    expect(document.querySelector("[data-slot='weapon'][data-active]")).not.toBeNull();
  });

  it("右键或双击已穿戴的装备报告卸下意图；空槽不报；说明在标题旁的“?”", () => {
    const onUnequip = vi.fn();
    open({ onUnequip });
    const weapon = within(screen.getByTestId("char-slots")).getByRole("button", { name: /青锋剑/u });
    fireEvent.contextMenu(weapon);
    fireEvent.doubleClick(weapon);
    expect(onUnequip.mock.calls.map((c) => c[0])).toEqual(["weapon", "weapon"]);
    expect(within(screen.getByRole("dialog")).getByRole("button", { name: /说明/u })).toBeTruthy();
  });

  it("卸下被拒的原因就地显示一行，可收起", () => {
    const onDismissNotice = vi.fn();
    open({ notice: "战斗中不能更换装备", onDismissNotice });
    const alert = screen.getByRole("alert");
    expect(alert.textContent).toContain("战斗中不能更换装备");
    fireEvent.click(within(alert).getByRole("button"));
    expect(onDismissNotice).toHaveBeenCalled();
  });

  it("打开装备详情时报 onInspect（调用方发 asset.instance.inspected）；再点同一件不重复报", () => {
    const onInspect = vi.fn();
    open({ onInspect });
    const weapon = within(screen.getByTestId("char-slots")).getByRole("button", { name: /青锋剑/u });
    fireEvent.click(weapon);
    fireEvent.click(weapon);
    expect(onInspect).toHaveBeenCalledTimes(1);
    expect(onInspect).toHaveBeenCalledWith("w1");
  });

  it("加载、错误、禁用走窗口状态区；没有装备也正常显示八个空槽", () => {
    open({ phase: "loading", character: null });
    expect(root().querySelector(".ui-panel")?.getAttribute("data-state")).toBe("loading");
    cleanup();
    open({ phase: "error", character: null, errorText: "x" });
    expect(screen.getByRole("alert").textContent).toContain("x");
    cleanup();
    open({ phase: "disabled", character: VIEW, disabledReason: "y" });
    expect(root().textContent).toContain("y");
    cleanup();
    open({ character: { ...VIEW, equipped: {} } });
    expect(screen.getByTestId("char-slots").querySelectorAll(".ui-slot[data-state='empty']")).toHaveLength(8);
  });
});

describe("装备格图标占位（总指挥 2026-12-14）", () => {
  it("没有 iconId 的装备画“装”字占位，有 iconId 的不画", () => {
    open({ character: { ...VIEW, equipped: { ...VIEW.equipped, weapon: { instanceId: "w1", name: "青锋剑", quality: "bao", bound: false, locked: false } } } });
    expect(root().querySelector("[data-slot='weapon'] [data-placeholder]")?.textContent).toBe("装");
  });

  it("有 iconId 时画图标（图未就绪时仍以“装”字兜底）", () => {
    open();
    expect(root().querySelector("[data-slot='weapon'] .ui-icon")).not.toBeNull();
  });
});

describe("属性详情 UI-CHAR-002：点属性行展开来源明细（服务端给的分组、来源、生效值、溢出）", () => {
  const HP = {
    id: "hp_max" as const, effective: 610, cap: 600, combatCap: 700, overflow: 10, unit: "flat" as const,
    sources: [
      { group: "base" as const, name: null, effective: 520, overflow: 0, capVersion: "" },
      { group: "equipment" as const, name: "月痕青锋", effective: 90, overflow: 10, capVersion: "v2" },
    ],
  };
  it("有来源时行可点开；展开后按分组列出来源与数值，溢出另标，带战斗上限；口径版本是内部编号，不显示", () => {
    open({ character: { ...VIEW, attrs: [HP] } });
    const toggle = screen.getByRole("button", { name: new RegExp(tc("loc.ui.char.attr.hp_max")) });
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByTestId("char-attr-hp_max-detail")).toBeNull();
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    const detail = screen.getByTestId("char-attr-hp_max-detail");
    const rows = within(detail).getAllByTestId("char-attr-source");
    expect(rows.map((r) => r.textContent)).toEqual([
      `${tc("loc.ui.char.source.base")}520`,
      `${tc("loc.ui.char.source.equipment")} · 月痕青锋90${tc("loc.ui.char.overflow", { value: "10" })}`,
    ]);
    expect(detail.textContent).toContain(tc("loc.ui.char.combat_cap", { value: "700" }));
    expect(detail.textContent).not.toContain("v2");
    fireEvent.click(toggle);
    expect(screen.queryByTestId("char-attr-hp_max-detail")).toBeNull();
  });
  it("规则行写规则名；有负数的区间两端都带正负号", () => {
    const ATK = { id: "attack" as const, effective: 47, max: 59, cap: null, overflow: 0, unit: "flat" as const, sources: [{ group: "other" as const, name: null, rule: "attack_spread" as const, effective: -6, max: 6, overflow: 0, capVersion: "" }] };
    open({ character: { ...VIEW, attrs: [ATK] } });
    fireEvent.click(screen.getByRole("button", { name: new RegExp(tc("loc.ui.char.attr.attack")) }));
    const row = within(screen.getByTestId("char-attr-attack-detail")).getByTestId("char-attr-source");
    expect(row.textContent).toBe(`${tc("loc.ui.char.source.rule.attack_spread")}${tc("loc.ui.char.range", { min: "-6", max: "+6" })}`);
  });
  it("上限截断行：写“超出本境界上限”和负值，不再另写溢出，悬停说明继续提升暂时无效", () => {
    const HP = { id: "hp_max" as const, effective: 180, cap: 180, overflow: 4, unit: "flat" as const, sources: [
      { group: "base" as const, name: null, effective: 100, overflow: 0, capVersion: "" },
      { group: "other" as const, name: null, rule: "stat_cap" as const, effective: -4, overflow: 4, capVersion: "" },
    ] };
    open({ character: { ...VIEW, attrs: [HP] } });
    fireEvent.click(screen.getByRole("button", { name: new RegExp(tc("loc.ui.char.attr.hp_max")) }));
    const rows = within(screen.getByTestId("char-attr-hp_max-detail")).getAllByTestId("char-attr-source");
    expect(rows[1]?.textContent).toBe(`${tc("loc.ui.char.source.rule.stat_cap")}-4`);
    expect(rows[1]?.getAttribute("title")).toBe(tc("loc.ui.char.source.rule.stat_cap_hint"));
    expect(rows[1]?.getAttribute("data-rule")).toBe("stat_cap");
  });
  it("没有来源明细的行不可点开", () => {
    open();
    expect(screen.queryByRole("button", { name: new RegExp(tc("loc.ui.char.attr.attack")) })).toBeNull();
  });
});

// 巡检 2026-12-29（总指挥裁定 7）：基础六项下面按组列出服务端下发的二级属性。
describe("二级属性分组", () => {
  it("每组一个小标题，行名取属性文案，万分比显示百分数、移速显示米每秒", () => {
    open({ character: { ...VIEW, secondary: [{ id: "offense", stats: [{ statId: "ATTACK_SPEED", value: 500, unit: "bps" }] }, { id: "other", stats: [{ statId: "MOVE_SPEED", value: 4000, unit: "mm_s" }] }] } });
    const groups = root().querySelectorAll("[data-attr-group]");
    expect([...groups].map((g) => g.getAttribute("data-attr-group"))).toEqual(["offense", "other"]);
    expect(groups[0]?.textContent).toContain(tc("loc.ui.char.group.offense"));
    expect(groups[0]?.textContent).toContain("5.0%");
    expect(groups[1]?.textContent).toContain(tc("loc.ui.char.unit.mps", { value: "4.0" }));
  });

  it("没有二级属性时不出分组", () => {
    open();
    expect(root().querySelector("[data-attr-group]")).toBeNull();
  });
});
