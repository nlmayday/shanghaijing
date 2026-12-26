// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { th } from "../../../i18n/hud";
import { encodeItemDrag, ITEM_DRAG_TYPE, type ItemDragPayload } from "../../../ui/item-drag";
import type { HotbarFailure, HudHotbar, HudHotbarCell } from "./hotbar-types";
import { SkillBar } from "./SkillBar";
import { EMPTY_SKILL_BAR, NO_SKILL_TIP, type HudSkill } from "./skill-types";

const skill = (slot: HudSkill["slot"], unlocked = true): HudSkill => ({
  skillId: `sk_${slot}`,
  slot,
  tip: NO_SKILL_TIP,
  name: `技能${slot}`,
  aimKind: "self",
  shape: { kind: "single" },
  rangeM: 0,
  unlocked,
  cooldownLeftMs: 0,
  cooldownTotalMs: 0,
  baseCooldownMs: 0,
  resourceShort: false,
  noTarget: false,
  outOfRange: false,
  offensive: false,
});

const pill = (over: Partial<HudHotbarCell> = {}): HudHotbarCell => ({ templateId: "pill", name: "归血散", count: 8, pending: false, ...over });

interface Calls {
  readonly assigned: [string, ItemDragPayload][];
  readonly cleared: string[];
  readonly used: string[];
}

function mount(cells: Record<string, HudHotbarCell>, over: { failure?: HotbarFailure | null; skills?: readonly HudSkill[] } = {}): Calls & { rerender: (c: Record<string, HudHotbarCell>) => void } {
  const calls: Calls = { assigned: [], cleared: [], used: [] };
  const make = (c: Record<string, HudHotbarCell>): HudHotbar => ({
    cells: new Map(Object.entries(c)),
    failure: over.failure ?? null,
    onAssign: (k, i) => calls.assigned.push([k, i]),
    onClear: (k) => calls.cleared.push(k),
    onUse: (k) => calls.used.push(k),
  });
  const bar = { ...EMPTY_SKILL_BAR, skills: over.skills ?? [skill("basic"), skill("s1"), skill("s2"), skill("s3")] };
  const node = (c: Record<string, HudHotbarCell>) => (
    <SkillBar bar={bar} phase="ready" net="ok" alive icon={() => <span />} onCast={() => undefined} onAim={() => undefined} hotbar={make(c)} />
  );
  const view = render(node(cells));
  return { ...calls, rerender: (c) => view.rerender(node(c)) };
}

const dropOn = (el: HTMLElement, payload: string | null): void => {
  const types = payload === null ? [] : [ITEM_DRAG_TYPE];
  fireEvent.drop(el, { dataTransfer: { types, getData: () => payload ?? "" } });
};
const consumable = encodeItemDrag({ templateId: "pill", category: "consumable" });

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("物品快捷栏：放入", () => {
  it("没有被已开放技能占用的格才是可放格：4–8、9、0、Q–P（W 是移动键除外）", () => {
    mount({});
    const free = screen.getAllByTestId(/^hotbar-free-/u).map((e) => e.getAttribute("data-testid")?.replace("hotbar-free-", ""));
    expect(free).toEqual(["4", "5", "6", "7", "8", "9", "0", "q", "e", "r", "t", "y", "u", "i", "o", "p"]);
  });

  it("已开放技能占着的格不接受物品；技能未开放的格（锁定）可以放", () => {
    mount({}, { skills: [skill("basic"), skill("s1"), skill("s2", false)] });
    expect(screen.queryByTestId("hotbar-free-1")).toBeNull();
    expect(screen.queryByTestId("hotbar-free-2")).not.toBeNull();
  });

  it("消耗品拖进空格：报告键名与物品", () => {
    const m = mount({});
    dropOn(screen.getByTestId("hotbar-free-4"), consumable);
    expect(m.assigned).toEqual([["4", { templateId: "pill", category: "consumable" }]]);
  });

  it("装备、兽魂、材料拖不进：显示原因，不报告", () => {
    const m = mount({});
    for (const category of ["equipment", "soul", "material"] as const) dropOn(screen.getByTestId("hotbar-free-4"), encodeItemDrag({ templateId: "x", category }));
    expect(m.assigned).toEqual([]);
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.hotbar.only_consumable"));
  });

  it("损坏的拖放数据不报告；不带物品身份的拖动（背包内移动）不拦截", () => {
    const m = mount({});
    dropOn(screen.getByTestId("hotbar-free-4"), "{bad");
    expect(m.assigned).toEqual([]);
    const ev = fireEvent.dragOver(screen.getByTestId("hotbar-free-4"), { dataTransfer: { types: ["application/x-shj-slot"] } });
    expect(ev).toBe(true);
    const ev2 = fireEvent.dragOver(screen.getByTestId("hotbar-free-4"), { dataTransfer: { types: [ITEM_DRAG_TYPE] } });
    expect(ev2).toBe(false);
  });

  it("已有物品的格也能换成别的消耗品", () => {
    const m = mount({ "4": pill() });
    dropOn(screen.getByTestId("hotbar-cell-4"), consumable);
    expect(m.assigned).toHaveLength(1);
  });
});

describe("物品快捷栏：显示", () => {
  it("显示物品名、数量；技能键不受影响", () => {
    mount({ "4": pill({ count: 12 }) });
    expect(screen.getByTestId("hotbar-count-4").textContent).toBe(th("loc.ui.hud.hotbar.count", { count: 12 }));
    expect(screen.getByRole("button", { name: /归血散/u })).not.toBeNull();
    expect(screen.getByTestId("skill-key-sk_s1")).not.toBeNull();
  });

  it("没有图标时画占位字", () => {
    mount({ "4": pill() });
    expect(screen.getByTestId("hotbar-cell-4").querySelector("[data-placeholder]")).not.toBeNull();
  });

  it("冷却：显示服务端给的剩余秒数", () => {
    mount({ "4": pill({ cooldown: { leftMs: 2300, totalMs: 5000 } }) });
    expect(screen.getByTestId("hotbar-cell-4").querySelector("[data-badge='cooldown']")?.textContent).toBe("3");
  });

  it("数量 0：保留并标灰；再获得后恢复", () => {
    const m = mount({ "4": pill({ count: 0 }) });
    expect(screen.getByTestId("hotbar-cell-4").getAttribute("data-empty")).toBe("true");
    m.rerender({ "4": pill({ count: 2 }) });
    expect(screen.getByTestId("hotbar-cell-4").getAttribute("data-empty")).toBeNull();
  });
});

describe("物品快捷栏：使用", () => {
  const press = (code: string, init: KeyboardEventInit = {}): void => {
    act(() => {
      window.dispatchEvent(new KeyboardEvent("keydown", { code, bubbles: true, cancelable: true, ...init }));
    });
  };

  it("按格子的键报告一次使用；Q–P 行同样", () => {
    const m = mount({ "4": pill(), Q: pill() });
    press("Digit4");
    press("KeyQ");
    expect(m.used).toEqual(["4", "Q"]);
  });

  it("点格子也使用", () => {
    const m = mount({ "5": pill() });
    fireEvent.click(screen.getByRole("button", { name: /归血散/u }));
    expect(m.used).toEqual(["5"]);
  });

  it("按住重复、带修饰键、没放物品的键都不触发", () => {
    const m = mount({ "4": pill() });
    press("Digit4", { repeat: true });
    press("Digit4", { ctrlKey: true });
    press("Digit5");
    press("KeyW");
    expect(m.used).toEqual([]);
  });

  it("在输入框里打字时不触发", () => {
    const m = mount({ "4": pill() });
    const input = document.createElement("input");
    document.body.append(input);
    act(() => {
      input.dispatchEvent(new KeyboardEvent("keydown", { code: "Digit4", bubbles: true }));
    });
    input.remove();
    expect(m.used).toEqual([]);
  });

  it("等服务端结果期间（pending）同格不重复发", () => {
    const m = mount({ "4": pill({ pending: true }) });
    press("Digit4");
    fireEvent.click(screen.getByRole("button", { name: /归血散/u }));
    expect(m.used).toEqual([]);
  });

  it("冷却中按键：显示剩余秒数原因，不发", () => {
    const m = mount({ "4": pill({ cooldown: { leftMs: 2300, totalMs: 5000 } }) });
    press("Digit4");
    expect(m.used).toEqual([]);
    expect(screen.getByTestId("hud-reason").textContent).toBe("冷却中，还剩 2.3 秒");
  });

  it("数量为 0 按键：说明没有了，不发", () => {
    const m = mount({ "4": pill({ count: 0 }) });
    press("Digit4");
    expect(m.used).toEqual([]);
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.hotbar.sold_out"));
  });

  it("服务端拒绝：在那一格显示原因", () => {
    mount({ "4": pill() }, { failure: { key: "4", text: "药效未散", n: 1 } });
    expect(screen.getByTestId("hud-reason").textContent).toBe("药效未散");
  });

  // 世界包减重（2026-12-26）：断网的文案在 HUD 分包里出，世界层只报“断网”这一种原因。
  it("断网用不了：显示断网说明", () => {
    mount({ "4": pill() }, { failure: { key: "4", kind: "offline", n: 1 } });
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.hotbar.offline"));
  });
});

describe("物品快捷栏：移出", () => {
  it("右键移出该格", () => {
    const m = mount({ "4": pill() });
    fireEvent.contextMenu(screen.getByTestId("hotbar-cell-4"));
    expect(m.cleared).toEqual(["4"]);
  });
});
