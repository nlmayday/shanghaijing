// @vitest-environment jsdom
// 世界侧给的拾取列表源（P2-C13）：按 HUD 轮询间隔读视图，视图对象没换就不重渲染。
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import hudConfig from "../hud/hud-config.json";
import { ConnectedLootList } from "./ConnectedLootList";
import type { LootListView } from "./LootList";
import type { LootDrop } from "./loot-model";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const NOW = 5_000_000;
const drop = (dropId: string): LootDrop => ({
  dropId,
  name: `item-${dropId}`,
  quality: "bao",
  category: "equipment",
  count: 1,
  bound: false,
  owner: "self",
  protectUntilMs: null,
  expiresAtMs: NOW + 100_000,
  highValue: false,
  riskSoul: false,
});
const ready = (drops: readonly LootDrop[]): LootListView => ({ phase: "ready", drops, bagFull: false, pending: [], notices: [] });

describe("ConnectedLootList", () => {
  it("没有附近掉落时不显示；走近后下一次轮询出现", () => {
    vi.useFakeTimers();
    let view = ready([]);
    const read = vi.fn(() => view);
    render(<ConnectedLootList source={{ read, onPick: vi.fn(), onPickAll: vi.fn() }} now={() => NOW} />);
    expect(screen.queryByTestId("loot-list")).toBeNull();
    view = ready([drop("a")]);
    act(() => {
      vi.advanceTimersByTime(hudConfig.pollMs);
    });
    expect(screen.getByTestId("loot-list")).toBeTruthy();
    expect(screen.getByText("item-a")).toBeTruthy();
  });

  // 开发机 2026-12-15：HUD 的 now 是本地时钟（performance.now），掉落到期是服务端 Unix 毫秒，
  // 用 HUD 的 now 算出“剩 1,797,314,760 秒”。源带服务端时钟时，列表按源的时钟算。
  it("源带服务端时钟时，到期秒数按源的时钟算，不用 HUD 的本地时钟", () => {
    const view = ready([drop("a")]);
    render(<ConnectedLootList source={{ read: () => view, now: () => NOW, onPick: vi.fn(), onPickAll: vi.fn() }} now={() => 10_000} />);
    expect(screen.getByTestId("loot-list").textContent).toContain("100");
    expect(screen.getByTestId("loot-list").textContent).not.toContain("4,990");
  });
});
