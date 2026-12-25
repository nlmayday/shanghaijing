// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tl } from "../../../i18n/loot";
import { RequestIdProvider } from "../../../ui/request-context";
import lootConfig from "./loot-config.json";
import { LootList, type LootListProps, type LootListView } from "./LootList";
import type { LootDrop } from "./loot-model";

afterEach(cleanup);

const NOW = 5_000_000;

const drop = (dropId: string, over: Partial<LootDrop> = {}): LootDrop => ({
  dropId,
  name: `item-${dropId}`,
  quality: "bao",
  category: "equipment",
  count: 1,
  bound: false,
  owner: "self",
  protectUntilMs: NOW + 20_000,
  expiresAtMs: NOW + 100_000,
  highValue: false,
  riskSoul: false,
  ...over,
});

const ready = (drops: readonly LootDrop[], over: Partial<Extract<LootListView, { phase: "ready" }>> = {}): LootListView => ({
  phase: "ready",
  drops,
  bagFull: false,
  pending: [],
  notices: [],
  ...over,
});

function show(view: LootListView, over: Partial<LootListProps> = {}) {
  let n = 0;
  const onPick = vi.fn();
  const onPickAll = vi.fn();
  const props: LootListProps = { view, now: () => NOW, onPick, onPickAll, ...over };
  const out = render(
    <RequestIdProvider value={() => `req-${(n += 1)}`}>
      <LootList {...props} />
    </RequestIdProvider>,
  );
  return { ...out, onPick, onPickAll };
}

const row = (dropId: string): HTMLElement => screen.getByTestId(`loot-row-${dropId}`);
const pickIn = (el: HTMLElement): HTMLElement => within(el).getByRole("button", { name: tl("loc.ui.loot.pick") });
const pickAll = (): HTMLElement => screen.getByRole("button", { name: tl("loc.ui.loot.pick_all") });

describe("拾取列表（UI-HUD-004）", () => {
  it("没有附近的掉落时不显示（靠近时才出现）", () => {
    const { container } = show(ready([]));
    expect(container.querySelector("[data-screen='UI-HUD-004']")).toBeNull();
  });

  it("每条显示名称、品阶（文字，不只靠颜色）、归属与总剩余时间；自己的掉落不显示保护剩余（保护挡的是别人）", () => {
    show(ready([drop("a")]));
    const r = row("a");
    expect(r.textContent).toContain("item-a");
    expect(r.dataset["quality"]).toBe("bao");
    expect(r.textContent).toContain(tl("loc.ui.loot.owner.self"));
    expect(r.textContent).not.toContain(tl("loc.ui.loot.protect", { seconds: 20 }));
    expect(r.textContent).toContain(tl("loc.ui.loot.expire", { seconds: 100 }));
  });

  it("单取：报 onPick(条目, request_id)；连点只发一条", () => {
    const { onPick } = show(ready([drop("a")]));
    fireEvent.click(pickIn(row("a")));
    fireEvent.click(pickIn(row("a")));
    expect(onPick).toHaveBeenCalledTimes(1);
    expect(onPick).toHaveBeenCalledWith("a", "req-1");
  });

  it("全取：报 onPickAll(能拾取的条目, request_id)；连点只发一条", () => {
    const { onPickAll } = show(ready([drop("a"), drop("b", { owner: "other" }), drop("c", { owner: "none", protectUntilMs: null })]));
    fireEvent.click(pickAll());
    fireEvent.click(pickAll());
    expect(onPickAll).toHaveBeenCalledTimes(1);
    expect(onPickAll).toHaveBeenCalledWith(["a", "c"], "req-1");
  });

  it("在途的条目显示等待，不能再点", () => {
    const { onPick } = show(ready([drop("a")], { pending: ["a"] }));
    const btn = pickIn(row("a"));
    expect(btn.getAttribute("aria-busy")).toBe("true");
    fireEvent.click(btn);
    expect(onPick).not.toHaveBeenCalled();
  });

  it("不属于自己、且在保护期内：拾取禁用并说明还要多久", () => {
    const { onPick } = show(ready([drop("b", { owner: "other" })]));
    const r = row("b");
    const btn = pickIn(r);
    expect(btn.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(btn);
    expect(onPick).not.toHaveBeenCalled();
    // 行里写短语，完整原因在悬停提示里。
    expect(r.textContent).toContain(tl("loc.ui.loot.protect", { seconds: 20 }));
    expect(r.title).toBe(tl("loc.ui.loot.block.protected", { seconds: 20 }));
    expect(r.textContent).toContain(tl("loc.ui.loot.owner.other"));
  });

  it("别人的专属掉落（ISS-331 教学武器）：禁用，写“仅归属者可拾取”，不写秒数", () => {
    show(ready([drop("p", { owner: "other", personal: true })]));
    const r = row("p");
    expect(pickIn(r).getAttribute("aria-disabled")).toBe("true");
    expect(r.textContent).toContain(tl("loc.ui.loot.personal"));
    expect(r.title).toBe(tl("loc.ui.loot.block.personal"));
  });

  it("背包满：单取与全取都禁用并说明；地面物品照常显示到期", () => {
    const { onPick, onPickAll } = show(ready([drop("a")], { bagFull: true }));
    expect(screen.getByTestId("loot-bag-full").textContent).toBe(tl("loc.ui.loot.bag_full_banner"));
    fireEvent.click(pickIn(row("a")));
    fireEvent.click(pickAll());
    expect(onPick).not.toHaveBeenCalled();
    expect(onPickAll).not.toHaveBeenCalled();
    // 背包满由顶部横幅说明，行里不重复；完整原因在悬停提示里。
    expect(row("a").title).toBe(tl("loc.ui.loot.block.bag_full"));
    expect(row("a").textContent).toContain(tl("loc.ui.loot.expire", { seconds: 100 }));
  });

  it("高价值归属物到期前强提示：条目标记，顶部出警示", () => {
    show(ready([drop("a", { highValue: true, expiresAtMs: NOW + lootConfig.urgentWarnMs - 1000 }), drop("b")]));
    expect(row("a").dataset["urgent"]).toBe("true");
    expect(row("b").dataset["urgent"]).toBeUndefined();
    expect(screen.getByRole("alert").textContent).toContain("item-a");
  });

  it("被别人先拾取：条目不在列表里，提示“已被拾取”，没有“获得”字样", () => {
    show(ready([drop("b")], { notices: [{ dropId: "a", name: "item-a", kind: "taken" }] }));
    expect(screen.queryByTestId("loot-row-a")).toBeNull();
    const notice = screen.getByTestId("loot-notice-a");
    expect(notice.textContent).toBe(tl("loc.ui.loot.notice.taken", { name: "item-a" }));
    expect(notice.textContent).not.toMatch(/获得/u);
  });

  it("风险魂标出；绑定标出", () => {
    show(ready([drop("s", { category: "soul", riskSoul: true, bound: true })]));
    expect(row("s").textContent).toContain(tl("loc.ui.loot.risk_soul"));
    expect(row("s").textContent).toContain(tl("loc.ui.loot.bound"));
  });

  it("已到期的条目不显示", () => {
    show(ready([drop("a", { expiresAtMs: NOW - 1 }), drop("b")]));
    expect(screen.queryByTestId("loot-row-a")).toBeNull();
    expect(row("b")).toBeTruthy();
  });

  it("加载、错误、禁用三态", () => {
    show({ phase: "loading" });
    expect(screen.getByTestId("loot-list").dataset["phase"]).toBe("loading");
    cleanup();
    show({ phase: "error", errorText: "x" });
    expect(screen.getByTestId("loot-list").textContent).toContain("x");
    cleanup();
    show({ phase: "disabled", disabledReason: "y" });
    expect(screen.getByTestId("loot-list").textContent).toContain("y");
  });
});

describe("拾取列表的行（总指挥意见：每条压成两行）", () => {
  it("每条两行：第一行品阶标记、名称、品阶与绑定，第二行归属与状态；按钮在行外靠右", () => {
    show(ready([drop("a")]));
    const r = row("a");
    expect(r.querySelectorAll(".hud-loot__line").length).toBe(2);
    expect(r.querySelector(".hud-loot__line:first-child .hud-loot__name")).not.toBeNull();
    expect(r.querySelector(".hud-loot__line:last-child .hud-loot__owner")).not.toBeNull();
  });
});
