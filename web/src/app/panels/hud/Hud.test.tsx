// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Profiler } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createAssetLoader } from "../../../assets/loader";
import { parseManifest } from "../../../assets/manifest";
import { AssetProvider } from "../../../assets/react";
import { Icon } from "../../../ui/Icon";
import { th } from "../../../i18n/hud";
import { createBufferedTelemetry } from "../../../telemetry/ui-events";
import Hud, { type HudProps } from "./Hud";
import { HUD_LAYOUT } from "./hud-layout";
import { EMPTY_HUD_VIEW, type HudMapShape, type HudTarget, type HudView } from "./hud-types";

const ICON = (id: string) => ({ id, type: "icon", file: `icons/${id}.png`, width: 64, height: 64, placeholder: true, license: "SHJ_PLACEHOLDER" });
const manifest = parseManifest({
  version: 1,
  entries: ["UI_SAFEZONE_DEFAULT_ICON_V001", "UI_DEATH_DEFAULT_ICON_V001", "UI_RESPAWN_DEFAULT_ICON_V001", "SKL_FLAW_DEFAULT_ICON_V001"].map(ICON),
});
const loader = () =>
  createAssetLoader<HTMLImageElement>({
    baseUrl: "packs/",
    loadManifest: async () => manifest,
    fetchResource: async (url) => Object.assign(document.createElement("img"), { src: url }),
    expectedBuild: null,
    report: () => undefined,
  });

const MAP: HudMapShape = {
  widthM: 100,
  heightM: 80,
  safeZones: [
    { kind: "circle", x: 20, y: 20, r: 10 },
    {
      kind: "polygon",
      points: [
        [50, 50],
        [70, 50],
        [60, 70],
      ],
    },
  ],
};

const TARGET: HudTarget = {
  id: "7",
  kind: "monster",
  name: "",
  templateId: "m101",
  hp: 60,
  hpMax: 100,
  shield: 0,
  distanceM: 5.2,
  statuses: [{ statusId: "flaw", stacks: 1 }],
};

const READY: HudView = {
  phase: "ready",
  self: { name: "青锋", realmNode: 3, hp: 80, hpMax: 100, mp: 40, mpMax: 50, shield: 0, alive: true, inSafeZone: false, statuses: [] },
  target: null,
  net: "ok",
  selfPos: { x: 10, y: 10 },
  dots: [],
  canCycle: true,
};

function show(initial: HudView, over: Partial<HudProps> = {}) {
  let current = initial;
  const read = vi.fn(() => current);
  const onCycleTarget = vi.fn();
  const renderIcon: HudProps["renderIcon"] = (id, label) => <Icon id={id} label={label} />;
  const props: HudProps = { read, map: MAP, renderIcon, onCycleTarget, telemetry: createBufferedTelemetry(), now: () => 1000, ...over };
  const commits = vi.fn();
  const view = render(
    <AssetProvider loader={loader()}>
      <Profiler id="hud" onRender={commits}>
        <Hud {...props} />
      </Profiler>
    </AssetProvider>,
  );
  return {
    ...view,
    props: { ...props, read, onCycleTarget },
    commits,
    set: (next: HudView) => {
      current = next;
    },
    tick: (ms: number) => act(() => void vi.advanceTimersByTime(ms)),
  };
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("UI-HUD-001 自身状态", () => {
  it("左上显示名称、生命、灵力与境界节点名，数值来自展示数据", () => {
    show(READY);
    const self = screen.getByTestId("hud-self");
    expect(within(self).getByText("青锋")).toBeTruthy();
    expect(within(self).getByText("炼气后期")).toBeTruthy();
    const hp = within(self).getByRole("progressbar", { name: th("loc.ui.hud.self.hp") });
    expect(hp.getAttribute("aria-valuenow")).toBe("80");
    expect(hp.getAttribute("aria-valuemax")).toBe("100");
    expect(within(self).getByText("80 / 100")).toBeTruthy();
    const mp = within(self).getByRole("progressbar", { name: th("loc.ui.hud.self.mp") });
    expect(mp.getAttribute("aria-valuenow")).toBe("40");
    expect(within(self).getByText("40 / 50")).toBeTruthy();
  });

  it("每 100 毫秒读一次；数据变了才更新显示", () => {
    const h = show(READY);
    expect(h.props.read).toHaveBeenCalledTimes(1);
    h.tick(100);
    expect(h.props.read).toHaveBeenCalledTimes(2);
    h.set({ ...READY, self: { ...READY.self!, hp: 55 } });
    expect(screen.queryByText("55 / 100")).toBeNull();
    h.tick(100);
    expect(screen.getByText("55 / 100")).toBeTruthy();
  });

  it("读到的数据没有变化时不重新渲染（不跟着 20 Hz 同步重渲染）", () => {
    const h = show(READY);
    const before = h.commits.mock.calls.length;
    // 每次读到的是内容相同、对象不同的新数据。
    h.props.read.mockImplementation(() => JSON.parse(JSON.stringify(READY)) as HudView);
    h.tick(1000);
    expect(h.props.read.mock.calls.length).toBeGreaterThanOrEqual(10);
    expect(h.commits.mock.calls.length).toBe(before);
  });

  it("subscribe 触发时立即刷新，不等下一个 100 毫秒", () => {
    let refresh: () => void = () => undefined;
    const h = show(READY, {
      subscribe: (cb) => {
        refresh = cb;
        return () => undefined;
      },
    });
    h.set({ ...READY, target: TARGET });
    act(() => refresh());
    expect(screen.getByTestId("hud-target-name").textContent).toBe("青丘狐灵");
  });

  it("卸载后不再轮询，并取消订阅", () => {
    const off = vi.fn();
    const h = show(READY, { subscribe: () => off });
    h.unmount();
    const calls = h.props.read.mock.calls.length;
    vi.advanceTimersByTime(500);
    expect(h.props.read.mock.calls.length).toBe(calls);
    expect(off).toHaveBeenCalled();
  });
});

describe("UI-HUD-002 目标框", () => {
  it("显示名称、生命、距离、关系；层级位置留空（协议未下发）", () => {
    show({ ...READY, target: TARGET });
    const frame = screen.getByTestId("hud-target");
    expect(within(frame).getByTestId("hud-target-name").textContent).toBe("青丘狐灵");
    expect(within(frame).getByText("60 / 100")).toBeTruthy();
    expect(within(frame).getByText(th("loc.ui.hud.target.distance", { meters: 5.2 }))).toBeTruthy();
    expect(within(frame).getByText(th("loc.ui.hud.target.relation.hostile"))).toBeTruthy();
    expect(within(frame).getByTestId("hud-target-rank").textContent).toBe("");
  });

  it("玩家目标显示“不可攻击”", () => {
    show({ ...READY, target: { ...TARGET, kind: "player", name: "乙", templateId: "" } });
    expect(screen.getByTestId("hud-target-name").textContent).toBe("乙");
    expect(screen.getByText(th("loc.ui.hud.target.relation.unattackable"))).toBeTruthy();
  });

  it("木桩显示木桩文案；没有文案的怪物回退显示模板 ID", () => {
    show({ ...READY, target: { ...TARGET, kind: "dummy", templateId: "" } });
    expect(screen.getByTestId("hud-target-name").textContent).toBe(th("loc.monster.dummy.name"));
    cleanup();
    vi.spyOn(console, "warn").mockImplementation(() => undefined);
    show({ ...READY, target: { ...TARGET, templateId: "m888" } });
    expect(screen.getByTestId("hud-target-name").textContent).toBe("m888");
  });

  it("目标离开视野或死亡（展示数据里目标为空）时清空，显示“未选中目标”", () => {
    const h = show({ ...READY, target: TARGET });
    expect(screen.getByTestId("hud-target-name")).toBeTruthy();
    h.set(READY);
    h.tick(100);
    expect(screen.queryByTestId("hud-target-name")).toBeNull();
    expect(within(screen.getByTestId("hud-target")).getByText(th("loc.ui.hud.target.empty"))).toBeTruthy();
  });

  it("目标有护盾时显示护盾量；状态图标在深色底板上", () => {
    show({ ...READY, target: { ...TARGET, shield: 12 } });
    expect(screen.getByText(th("loc.ui.hud.target.shield", { value: 12 }))).toBeTruthy();
    const plate = screen.getByTestId("hud-target").querySelector(".hud-status");
    expect(plate).not.toBeNull();
  });
});

describe("安全区标识", () => {
  it("在安全区内显示文字加图标；不在时不显示", async () => {
    const h = show({ ...READY, self: { ...READY.self!, inSafeZone: true } });
    const badge = screen.getByTestId("hud-safe-zone");
    expect(within(badge).getByText(th("loc.ui.hud.safe_zone"))).toBeTruthy();
    expect(within(badge).getByRole("img", { name: th("loc.ui.hud.safe_zone") })).toBeTruthy();
    h.set(READY);
    h.tick(100);
    expect(screen.queryByTestId("hud-safe-zone")).toBeNull();
  });
});

describe("控件：目标切换、设置、网络", () => {
  it("目标切换按钮点击调用回调", () => {
    const h = show(READY);
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.target.cycle") }));
    expect(h.props.onCycleTarget).toHaveBeenCalledTimes(1);
  });

  it("视野内没有可选目标时禁用并说明原因，点击不触发回调", () => {
    const h = show({ ...READY, canCycle: false });
    const btn = screen.getByRole("button", { name: th("loc.ui.hud.target.cycle") });
    expect(btn.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(btn);
    expect(h.props.onCycleTarget).not.toHaveBeenCalled();
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.target.cycle_none"));
  });

  it("设置按钮显示为禁用，点击说明“设置面板未开放”", () => {
    show(READY);
    const btn = screen.getByRole("button", { name: th("loc.ui.hud.settings") });
    expect(btn.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(btn);
    expect(screen.getByText(th("loc.ui.hud.settings_disabled"))).toBeTruthy();
  });

  it.each([
    ["ok", "loc.ui.hud.net.ok"],
    ["weak", "loc.ui.hud.net.weak"],
    ["down", "loc.ui.hud.net.down"],
  ] as const)("网络 %s 有各自的图形与文案", (net, key) => {
    show({ ...READY, net });
    const badge = screen.getByTestId("hud-net");
    expect(badge.getAttribute("data-level")).toBe(net);
    expect(badge.getAttribute("aria-label")).toBe(th(key));
    expect(badge.querySelector("svg")).not.toBeNull();
  });
});

describe("小地图雏形", () => {
  it("画自身、可见实体点与安全区轮廓，三种标记形状各异", () => {
    show({
      ...READY,
      dots: [
        { x: 30, y: 30, kind: "monster" },
        { x: 31, y: 30, kind: "monster" },
        { x: 40, y: 10, kind: "player" },
      ],
    });
    const map = screen.getByTestId("hud-minimap");
    expect(map.getAttribute("aria-label")).toBe(th("loc.ui.hud.minimap.label"));
    expect(map.querySelectorAll("[data-mark='self']")).toHaveLength(1);
    expect(map.querySelectorAll("[data-mark='monster']")).toHaveLength(2);
    expect(map.querySelectorAll("[data-mark='player']")).toHaveLength(1);
    expect(map.querySelectorAll("[data-zone='safe']")).toHaveLength(2);
  });

  it("自身位置随展示数据移动", () => {
    const h = show(READY);
    const before = screen.getByTestId("hud-minimap").querySelector("[data-mark='self']")?.getAttribute("transform");
    h.set({ ...READY, selfPos: { x: 60, y: 40 } });
    h.tick(100);
    const after = screen.getByTestId("hud-minimap").querySelector("[data-mark='self']")?.getAttribute("transform");
    expect(after).not.toBe(before);
  });
});

describe("五种状态", () => {
  it("加载：只显示加载提示，不显示数值", () => {
    show(EMPTY_HUD_VIEW);
    const self = screen.getByTestId("hud-self");
    expect(self.getAttribute("role")).toBe("status");
    expect(self.textContent).toBe(th("loc.ui.hud.loading"));
    expect(screen.queryByRole("progressbar")).toBeNull();
  });

  it("错误：显示错误文案（alert）", () => {
    show({ ...EMPTY_HUD_VIEW, phase: "error", net: "down" });
    const self = screen.getByTestId("hud-self");
    expect(self.getAttribute("role")).toBe("alert");
    expect(self.textContent).toBe(th("loc.ui.hud.error"));
  });

  it("空：没有目标、没有实体点", () => {
    show(READY);
    expect(within(screen.getByTestId("hud-target")).getByText(th("loc.ui.hud.target.empty"))).toBeTruthy();
    expect(screen.getByTestId("hud-minimap").querySelectorAll("[data-mark='monster']")).toHaveLength(0);
  });

  it("禁用：自身倒下时显示死亡图标与文案，目标切换禁用并说明原因", () => {
    const h = show({ ...READY, self: { ...READY.self!, hp: 0, alive: false }, canCycle: false });
    const self = screen.getByTestId("hud-self");
    expect(within(self).getByText(th("loc.ui.hud.self.dead"))).toBeTruthy();
    expect(within(self).getByRole("img", { name: th("loc.ui.hud.self.dead") })).toBeTruthy();
    const btn = screen.getByRole("button", { name: th("loc.ui.hud.target.cycle") });
    expect(btn.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(btn);
    expect(screen.getByText(th("loc.ui.hud.target.cycle_dead"))).toBeTruthy();
    expect(h.props.onCycleTarget).not.toHaveBeenCalled();
  });
});

describe("布局与触控尺寸", () => {
  it("每个元素的位置与尺寸取自布局规格", () => {
    show(READY);
    const slot = screen.getByTestId("hud-slot-minimap");
    const spec = HUD_LAYOUT.find((r) => r.id === "minimap")!;
    expect(slot.style.getPropertyValue("--hw")).toBe(String(spec.w));
    expect(slot.style.getPropertyValue("--hh")).toBe(String(spec.h));
    expect(slot.getAttribute("data-anchor")).toBe(spec.anchor);
  });

  it("两个可点按钮的槽不小于 44×44", () => {
    show(READY);
    for (const id of ["target-cycle", "settings"]) {
      const slot = screen.getByTestId(`hud-slot-${id}`);
      expect(Number(slot.style.getPropertyValue("--hw")), id).toBeGreaterThanOrEqual(44);
      expect(Number(slot.style.getPropertyValue("--hh")), id).toBeGreaterThanOrEqual(44);
    }
  });

  it("没有任何未实现的系统入口（背包、技能、聊天等）", () => {
    show(READY);
    const names = screen.getAllByRole("button").map((b) => b.getAttribute("aria-label") ?? b.textContent);
    expect(names.sort()).toEqual([th("loc.ui.hud.settings"), th("loc.ui.hud.target.cycle")].sort());
  });
});

describe("埋点", () => {
  it("进入时发 UI-HUD-001 的 opened 与 loaded；首次读到数据后 loaded 为 ready", () => {
    const telemetry = createBufferedTelemetry();
    const h = show(EMPTY_HUD_VIEW, { telemetry });
    const names = () => telemetry.recent().map((e) => `${e.name}:${"screen_id" in e ? e.screen_id : ""}`);
    expect(names()).toEqual(["ui.screen.opened:UI-HUD-001"]);
    h.set(READY);
    h.tick(100);
    expect(names()).toEqual(["ui.screen.opened:UI-HUD-001", "ui.screen.loaded:UI-HUD-001"]);
    const loaded = telemetry.recent()[1];
    expect(loaded).toMatchObject({ state: "ready" });
  });

  it("选中目标时发 UI-HUD-002 的 opened 与 loaded，同一目标只发一次", () => {
    const telemetry = createBufferedTelemetry();
    const h = show(READY, { telemetry });
    const count = () => telemetry.recent().filter((e) => "screen_id" in e && e.screen_id === "UI-HUD-002").length;
    expect(count()).toBe(0);
    h.set({ ...READY, target: TARGET });
    h.tick(100);
    expect(count()).toBe(2);
    h.set({ ...READY, target: { ...TARGET, hp: 10 } });
    h.tick(100);
    expect(count()).toBe(2);
  });
});
