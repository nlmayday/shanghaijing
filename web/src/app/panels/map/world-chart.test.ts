import { describe, expect, it } from "vitest";
import gates from "./gate-destinations.json";
import { worldChartOf } from "./world-chart";

// 世界地图水墨示意图（总指挥 2026-12-25 选方案 3）：节点方位按命名圣经 03_content/05 的山海城条目
// （东南门通青丘、东门通黑水、西南门通赤炎），连线以传送门表（= portals.yaml）为准。SVG 坐标：x 向东、y 向下（向南）。
describe("世界示意图", () => {
  const chart = worldChartOf("w02");
  const at = (id: string) => {
    const n = chart.nodes.find((x) => x.mapId === id);
    if (n === undefined) throw new Error(id);
    return n;
  };

  it("传送门表里出现的每张图都有节点", () => {
    const maps = new Set(Object.values(gates).flatMap((g) => [g.from, g.to]));
    expect(chart.nodes.map((n) => n.mapId).sort()).toEqual([...maps].sort());
  });

  it("方位：青丘在山海城东南、黑水泽在正东、赤炎山在西南", () => {
    const city = at("town01");
    expect(at("w01").x > city.x && at("w01").y > city.y).toBe(true);
    expect(at("w02").x > city.x && Math.abs(at("w02").y - city.y) < 10).toBe(true);
    expect(at("w03").x < city.x && at("w03").y > city.y).toBe(true);
  });

  it("连线：传送门两头去重成无向边", () => {
    expect(chart.edges.map((e) => [e.a, e.b].sort().join("-")).sort()).toEqual(["town01-w01", "town01-w02", "town01-w03", "w01-w02"]);
  });

  it("当前所在的图标出并已知；其余在服务端给发现状态之前都是未知", () => {
    expect(at("w02")).toMatchObject({ current: true, known: true });
    expect(chart.nodes.filter((n) => n.mapId !== "w02").every((n) => !n.current && !n.known)).toBe(true);
  });
});

describe("世界示意图按已发现地图标已知（后端 f84e2ace）", () => {
  it("已发现的图写名字，没发现的仍是云雾；当前所在总算已知", () => {
    const chart = worldChartOf("w02", ["town01", "w01"]);
    const known = Object.fromEntries(chart.nodes.map((n) => [n.mapId, n.known]));
    expect(known).toEqual({ town01: true, w01: true, w02: true, w03: false });
  });
});
