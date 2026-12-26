// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { tm } from "../../../i18n/map";
import { mapShapeOf } from "../../../world/hud-source";
import type { BakedMap } from "../../../world/predict/bake-types";
import GameMapWindow from "./GameMapWindow";

// P2-C10 世界接线：游戏页里的地图窗口，取当前地图的烘焙数据；传送合同未落地，不出现传送入口。
// jsdom 环境读不了样例文件，这里直接给一张 20×20 米的小图：一个圆形安全区（内有复活点）、一个区域出口。
const bake: BakedMap = {
  mapId: "test_map",
  navmeshVersion: 1,
  contentHash: "x",
  widthMm: 20000,
  heightMm: 20000,
  cellMm: 500,
  cols: 40,
  rows: 40,
  walkable: [],
  blockers: [],
  cameraZoom: 1,
  cameraZones: [],
  safeZones: [{ id: "safe", shape: { kind: "circle", xMm: 4000, yMm: 4000, radiusMm: 3000 } }],
  spawnCircles: [],
  spawnPoints: [],
  markers: [{ id: "gate_e", type: "GATE", xMm: 19500, yMm: 9000, radiusMm: 0, enabled: false, artId: null }],
  props: [],
  respawnPoints: [{ id: "r", xMm: 4000, yMm: 3000, nameKey: null }],
  ground: { defaultMaterial: "grass", areas: [], paths: [] },
};

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const open = (self: () => { x: number; y: number; facingMdeg?: number } = () => ({ x: 5, y: 5 })) => {
  const onClose = vi.fn();
  render(<GameMapWindow bake={bake} shape={mapShapeOf(bake, false)} readSelf={self} initial={{ x: 0, y: 0 }} onClose={onClose} />);
  return onClose;
};

const tab = (id: "world" | "region"): HTMLElement => screen.getByRole("tab", { name: new RegExp(tm(`loc.ui.map.tab.${id}`), "u") });

describe("游戏页的地图窗口", () => {
  it("世界地图：当前区域已知（右栏卡片）；未知区域画在示意图的云雾里，不再出“未知区域”卡片；没有传送按钮", () => {
    open();
    expect(document.querySelector(`[data-region-id='${bake.mapId}'][data-known='true']`)).not.toBeNull();
    expect(document.querySelectorAll(".map-region[data-known='false']")).toHaveLength(0);
    expect(screen.getByTestId("world-chart").querySelectorAll("[data-chart-node][data-known='false']").length).toBeGreaterThan(0);
    expect(screen.queryByRole("button", { name: tm("loc.ui.map.teleport.open") })).toBeNull();
  });

  it("区域地图：画营地、复活点、出口，自己的箭头随位置刷新", () => {
    let pos = { x: 5, y: 5 };
    open(() => pos);
    fireEvent.click(tab("region"));
    expect(document.querySelector("[data-screen='UI-MAP-002']")).not.toBeNull();
    for (const kind of ["camp", "respawn", "exit"]) expect(document.querySelector(`.hud-map [data-mark='${kind}']`), kind).not.toBeNull();
    const before = document.querySelector("[data-mark='self']")?.getAttribute("transform");
    pos = { x: 12, y: 9 };
    act(() => void vi.advanceTimersByTime(1000));
    expect(document.querySelector("[data-mark='self']")?.getAttribute("transform")).not.toBe(before);
  });

  it("关闭按钮报告 onClose", () => {
    const onClose = open();
    fireEvent.click(screen.getByRole("button", { name: /关闭/u }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});

describe("游戏页地图窗口接已发现地图（后端 f84e2ace）", () => {
  it("给了已发现地图：示意图把它们画成已知，右栏多出它们的卡片", () => {
    render(<GameMapWindow bake={bake} shape={mapShapeOf(bake, false)} readSelf={() => ({ x: 5, y: 5 })} readDiscovered={() => ["town01", "w01"]} initial={{ x: 0, y: 0 }} onClose={vi.fn()} />);
    const chart = screen.getByTestId("world-chart");
    expect(chart.querySelector("[data-chart-node='town01']")?.getAttribute("data-known")).toBe("true");
    expect(chart.querySelector("[data-chart-node='w03']")?.getAttribute("data-known")).toBe("false");
    expect(document.querySelector("[data-region-id='w01'][data-known='true']")).not.toBeNull();
  });
});
