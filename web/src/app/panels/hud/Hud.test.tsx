// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Profiler } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createAssetLoader } from "../../../assets/loader";
import { parseManifest } from "../../../assets/manifest";
import { AssetProvider } from "../../../assets/react";
import { Icon } from "../../../ui/Icon";
import { t } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { createBufferedTelemetry } from "../../../telemetry/ui-events";
import Hud, { type HudProps } from "./Hud";
import hudConfig from "./hud-config.json";
import { DOCK_PUSH_K, HUD_LAYOUT, rectById } from "./hud-layout";
import { EMPTY_SKILL_BAR, NO_SKILL_TIP, type HudSkill } from "./skill-types";
import { EMPTY_GROUND, EMPTY_HUD_VIEW, IDLE_LINK, type HudDeath, type HudLink, type HudMapShape, type HudTarget, type HudView } from "./hud-types";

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
  ground: EMPTY_GROUND,
  blockers: [],
  spawnAreas: [
    { x: 78, y: 60, r: 16 },
    { x: 30, y: 70, r: 5 },
  ],
};

const TARGET: HudTarget = {
  id: "7",
  kind: "monster",
  name: "",
  templateId: "m101",
  artId: "MON_M101_DEFAULT_ART_V001",
  classId: "",
  hp: 60,
  hpMax: 100,
  shield: 0,
  distanceM: 5.2,
  returning: false,
  statuses: [{ statusId: "flaw", stacks: 1 }],
  rank: null,
};

const READY: HudView = {
  phase: "ready",
  self: { name: "青锋", classId: "qmj", realmNode: 3, hp: 80, hpMax: 100, mp: 40, mpMax: 50, shield: 0, alive: true, inSafeZone: false, statuses: [] },
  target: null,
  net: "ok",
  selfPos: { x: 10, y: 10 },
  selfFacingMdeg: 0,
  dots: [],
  canCycle: true,
  link: IDLE_LINK,
  death: null,
  skillBar: EMPTY_SKILL_BAR,
  mapId: "w01",
  exp: { current: 376, required: 1000, full: false },
};

function show(initial: HudView, over: Partial<HudProps> = {}) {
  let current = initial;
  const read = vi.fn(() => current);
  const onCycleTarget = vi.fn();
  const onCast = vi.fn();
  const onAimPreview = vi.fn();
  const onRespawn = vi.fn();
  const onRetryNet = vi.fn();
  const onBackToLogin = vi.fn();
  const renderIcon: HudProps["renderIcon"] = (id, label) => <Icon id={id} label={label} />;
  const props: HudProps = { read, map: MAP, renderIcon, onCycleTarget, onCast, onAimPreview, onRespawn, onRetryNet, onBackToLogin, telemetry: createBufferedTelemetry(), now: () => 1000, ...over };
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
    props: { ...props, read, onCycleTarget, onCast, onAimPreview, onRespawn, onRetryNet, onBackToLogin },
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
    // 境界写在名字旁（方案 C 第三轮），名字与境界同一行。
    expect(within(self).getByTestId("hud-self-realm").textContent).toBe("炼气后期");
    expect(within(self).queryByTestId("hud-self-badge")).toBeNull();
    const hp = within(self).getByRole("progressbar", { name: th("loc.ui.hud.self.hp") });
    expect(hp.getAttribute("aria-valuenow")).toBe("80");
    expect(hp.getAttribute("aria-valuemax")).toBe("100");
    expect(within(self).getByText("80 / 100")).toBeTruthy();
    const mp = within(self).getByRole("progressbar", { name: th("loc.ui.hud.self.mp") });
    expect(mp.getAttribute("aria-valuenow")).toBe("40");
    expect(within(self).getByText("40 / 50")).toBeTruthy();
  });

  it("头像是门派立绘取脸（与选角页同一资源 ID 与取脸样式），图没到时显示门派首字", () => {
    show(READY);
    const avatar = within(screen.getByTestId("hud-self")).getByRole("img", { name: th("loc.ui.hud.self.avatar", { sect: "青冥剑宗" }) });
    const art = avatar.querySelector("[data-asset-id]");
    expect(art?.getAttribute("data-asset-id")).toBe("CHR_QMJ_DEFAULT_PORTRAIT_V001");
    expect(art?.classList.contains("ui-art--face")).toBe(true);
    expect(avatar.querySelector(".hud-avatar__glyph")?.textContent).toBe("青");
  });

  // 怪物图鉴图的资源 ID 由服务端随外观下发（EntityAppearance.art_id，后端 60138f70），客户端不再按模板 ID 拼。
  it("目标头像：怪物用服务端下发的图鉴图 art_id 取脸（宽图取脸变体）；玩家用门派立绘；木桩用 CSS 兜底", () => {
    const h = show({ ...READY, target: TARGET });
    const art = (): Element | null => screen.getByTestId("hud-target").querySelector("[data-asset-id]");
    expect(art()?.getAttribute("data-asset-id")).toBe("MON_M101_DEFAULT_ART_V001");
    expect(art()?.classList.contains("ui-art--face")).toBe(true);
    expect(art()?.classList.contains("ui-art--face-wide")).toBe(true);
    h.set({ ...READY, target: { ...TARGET, kind: "player", name: "寒露", templateId: "", classId: "qmj" } });
    h.tick(100);
    expect(art()?.getAttribute("data-asset-id")).toBe("CHR_QMJ_DEFAULT_PORTRAIT_V001");
    h.set({ ...READY, target: { ...TARGET, kind: "dummy", templateId: "", artId: "" } });
    h.tick(100);
    expect(art()).toBeNull();
  });

  it("怪物没有 art_id（例如开发用的 m_dev_brute）：不按模板 ID 猜图，用 CSS 兜底", () => {
    const h = show({ ...READY, target: { ...TARGET, templateId: "m101", artId: "" } });
    h.tick(100);
    expect(screen.getByTestId("hud-target").querySelector("[data-asset-id]")).toBeNull();
  });

  it("增益图标位：没有增益时不显示图标，但这一排的格子仍占着位置", () => {
    show(READY);
    const row = screen.getByTestId("hud-slot-self-status");
    expect(row.querySelectorAll(".hud-status")).toHaveLength(0);
    cleanup();
    show({ ...READY, self: { ...READY.self!, statuses: [{ statusId: "flaw", stacks: 1 }] } });
    expect(screen.getByTestId("hud-slot-self-status").querySelectorAll(".hud-status")).toHaveLength(1);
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
  it("层级显示服务端下发的怪物层级（DEC-2026-124③）", () => {
    show({ ...READY, target: { ...TARGET, rank: "cave_boss" } });
    expect(screen.getByTestId("hud-target-rank").textContent).toBe(th("loc.ui.hud.target.rank.cave_boss"));
  });

  it("显示名称、生命、距离、关系；没有层级（玩家、木桩）时层级位置留空", () => {
    show({ ...READY, target: TARGET });
    const frame = screen.getByTestId("hud-target");
    expect(within(frame).getByTestId("hud-target-name").textContent).toBe("青丘狐灵");
    expect(within(frame).getByText("60 / 100")).toBeTruthy();
    expect(within(frame).getByText(th("loc.ui.hud.target.distance", { meters: 5.2 }))).toBeTruthy();
    expect(within(frame).getByText(th("loc.ui.hud.target.relation.hostile"))).toBeTruthy();
    expect(within(frame).getByTestId("hud-target-rank").textContent).toBe("");
  });

  it("怪物回位中：目标框显示“回位中”（服务端状态位，回位期间免伤）；不在回位时不显示", () => {
    const h = show({ ...READY, target: { ...TARGET, returning: true } });
    expect(within(screen.getByTestId("hud-target")).getByTestId("hud-target-returning").textContent).toBe(th("loc.ui.hud.target.returning"));
    h.set({ ...READY, target: TARGET });
    h.tick(100);
    expect(screen.queryByTestId("hud-target-returning")).toBeNull();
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

  it("没选中目标（含目标离开视野或死亡）时整个目标框不显示，只留切换目标的小按钮（方案 C）", () => {
    const h = show({ ...READY, target: TARGET });
    expect(screen.getByTestId("hud-target")).toBeTruthy();
    h.set({ ...READY, target: null });
    h.tick(100);
    expect(screen.queryByTestId("hud-slot-target")).toBeNull();
    expect(screen.queryByTestId("hud-target")).toBeNull();
    expect(screen.getByTestId("hud-slot-target-cycle")).toBeTruthy();
  });

  // 总指挥 2026-12-29：目标的状态图标移到目标框正下方的两行格（hud-target-buffs），目标框里不再放。
  it("目标有护盾时显示护盾量；状态图标在目标框下方的格子里", () => {
    show({ ...READY, target: { ...TARGET, shield: 12 } });
    expect(screen.getByText(th("loc.ui.hud.target.shield", { value: 12 }))).toBeTruthy();
    expect(screen.getByTestId("hud-target").querySelector(".hud-status")).toBeNull();
    expect(screen.getByTestId("hud-target-buffs").querySelector(".hud-status")).not.toBeNull();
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

// P2-S07f（总指挥 2026-12-25）：头像框里显示“战斗中”和离脱战的秒数，脱战后消失；数据取服务端，不在客户端判断。
describe("战斗中标记", () => {
  it("战斗中显示“战斗中 · N 秒”；脱战后消失；战斗中不显示安全区标识", () => {
    const h = show({ ...READY, self: { ...READY.self!, combat: { leavesInS: 4 } } });
    const badge = screen.getByTestId("hud-combat");
    expect(badge.textContent).toBe(th("loc.ui.hud.combat", { seconds: 4 }));
    h.set({ ...READY, self: { ...READY.self!, combat: { leavesInS: 0 } } });
    h.tick(100);
    expect(screen.getByTestId("hud-combat").textContent).toBe(th("loc.ui.hud.combat_ending"));
    h.set(READY);
    h.tick(100);
    expect(screen.queryByTestId("hud-combat")).toBeNull();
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

  it("右下系统按钮里的设置（齿轮）由 systemHandlers.settings 接（总指挥 2026-12-25：直接打开设置）；没给时置灰并提示即将开放", () => {
    const settings = vi.fn();
    show(READY, { systemHandlers: { settings } });
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.system.name.settings") }));
    expect(settings).toHaveBeenCalledTimes(1);
    cleanup();
    show(READY);
    const btn = screen.getByRole("button", { name: th("loc.ui.hud.system.name.settings") });
    expect(btn.getAttribute("aria-disabled")).toBe("true");
    vi.useFakeTimers();
    fireEvent.pointerEnter(btn.closest(".ui-tip-anchor") as HTMLElement);
    act(() => void vi.advanceTimersByTime(2000));
    expect(screen.getByRole("tooltip").textContent).toContain(t("loc.ui.common.unopened.text"));
    vi.useRealTimers();
  });

  it("右下其余 7 个系统按钮都置灰：资产窗口在后端 P2-B04 合入前不挂进游戏页", () => {
    show(READY, { systemHandlers: { settings: vi.fn() } });
    for (const name of ["character", "bag", "skills", "quest", "sect", "friends", "shop"]) {
      expect(screen.getByTestId(`hud-sys-${name}`).getAttribute("aria-disabled"), name).toBe("true");
    }
  });

  it("回城按钮在小地图左侧那一列；提示里带快捷键；按下报告 onRecall（开始或取消由服务端状态决定）", () => {
    const h = show(READY, { onRecall: vi.fn() });
    const btn = screen.getByRole("button", { name: th("loc.ui.hud.recall.button", { key: hudConfig.keyLabels.recall }) });
    fireEvent.click(btn);
    expect(h.props.onRecall).toHaveBeenCalledTimes(1);
  });

  it("没给 onRecall 时不显示回城按钮", () => {
    show(READY);
    expect(screen.queryByTestId("hud-slot-recall")).toBeNull();
  });

  it("小地图框：上方地图名、下沿坐标（米，向下取整）与分线标识“分线 1”（总指挥 2026-12-25：正式文案走文案表；服务端下发分线前固定 1）", () => {
    show({ ...READY, selfPos: { x: 10.7, y: 20.2 } });
    expect(screen.getByTestId("hud-map-name").textContent).toBe("青丘外围");
    expect(screen.getByTestId("hud-map-coords").textContent).toBe(th("loc.ui.hud.map.coords", { x: 10, y: 20 }));
    expect(screen.getByTestId("hud-map-info").textContent).toMatch(/分线\s1/u);
    expect(screen.getByTestId("hud-map-info").textContent).not.toContain("一线");
  });

  it("小地图默认 2 倍（看身边，整张图交给区域地图，总指挥 2026-12-08）", () => {
    show(READY);
    expect(screen.getByTestId("hud-minimap").getAttribute("data-zoom")).toBe("2");
  });

  it("小地图放大缩小：整图时缩小禁用，放到最大时放大禁用", () => {
    show(READY);
    const zoomIn = screen.getByRole("button", { name: th("loc.ui.hud.map.zoom_in") });
    const zoomOut = screen.getByRole("button", { name: th("loc.ui.hud.map.zoom_out") });
    for (let i = 0; i < hudConfig.minimapZoomLevels.length; i += 1) fireEvent.click(zoomOut);
    expect(zoomOut.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByTestId("hud-minimap").getAttribute("data-zoom")).toBe(String(hudConfig.minimapZoomLevels[0]));
    for (let i = 1; i < hudConfig.minimapZoomLevels.length; i += 1) fireEvent.click(zoomIn);
    expect(screen.getByTestId("hud-minimap").getAttribute("data-zoom")).toBe(String(hudConfig.minimapZoomLevels.at(-1)));
    expect(zoomIn.getAttribute("aria-disabled")).toBe("true");
    expect(zoomOut.getAttribute("aria-disabled")).toBe("false");
  });

  it("世界地图按钮接地图窗口；没给 onOpenMap 时置灰", () => {
    const onOpenMap = vi.fn();
    show(READY, { onOpenMap });
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.map.world", { key: hudConfig.keyLabels.map }) }));
    expect(onOpenMap).toHaveBeenCalledTimes(1);
    cleanup();
    show(READY);
    expect(screen.getByRole("button", { name: th("loc.ui.hud.map.world", { key: hudConfig.keyLabels.map }) }).getAttribute("aria-disabled")).toBe("true");
  });

  it("经验条显示服务端下发的修为进度；聊天框在左下", () => {
    show(READY);
    expect(screen.getByTestId("hud-exp-value").textContent).toBe(th("loc.ui.hud.exp.percent", { value: "37.60" }));
    expect(screen.getByTestId("hud-slot-chat")).toBeTruthy();
  });

  it("月弧资源槽显示自身的生命与灵力", () => {
    show(READY);
    expect(screen.getByTestId("hud-arc-hp").getAttribute("aria-valuenow")).toBe("80");
    expect(screen.getByTestId("hud-arc-mp").getAttribute("aria-valuenow")).toBe("40");
  });

  it.each([
    ["ok", "loc.ui.hud.net.ok"],
    ["weak", "loc.ui.hud.net.weak"],
    ["reconnecting", "loc.ui.hud.net.reconnecting"],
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

  it("刷怪池标在小地图上（用户试玩：进图知道往哪走找怪），形状与安全区不同", () => {
    show(READY);
    const pools = screen.getByTestId("hud-minimap").querySelectorAll("[data-zone='spawn']");
    expect(pools).toHaveLength(2);
    expect(pools[0]?.getAttribute("cx")).toBe("78");
    expect(pools[0]?.getAttribute("cy")).toBe(String(80 - 60));
    expect(pools[0]?.getAttribute("r")).toBe("16");
    expect(pools[0]?.getAttribute("class")).not.toBe(screen.getByTestId("hud-minimap").querySelector("[data-zone='safe']")?.getAttribute("class"));
  });

  it("地点标记（P2-C10）：给了 mapMarks 才画营地、界碑、出口、任务目标", () => {
    show(READY, { mapMarks: [{ x: 10, y: 10, kind: "waystone" }, { x: 90, y: 40, kind: "exit" }] });
    const map = screen.getByTestId("hud-minimap");
    expect(map.querySelector("[data-mark='waystone']")).not.toBeNull();
    expect(map.querySelector("[data-mark='exit']")).not.toBeNull();
  });

  it("给了 onOpenMap（P2-C10 世界接线）：点小地图打开地图，按钮名带地图快捷键", () => {
    const onOpenMap = vi.fn();
    show(READY, { onOpenMap });
    const btn = screen.getByRole("button", { name: th("loc.ui.hud.minimap.open", { key: hudConfig.keyLabels.map }) });
    expect(btn.contains(screen.getByTestId("hud-minimap"))).toBe(true);
    fireEvent.click(btn);
    expect(onOpenMap).toHaveBeenCalledTimes(1);
  });

  it("没给 onOpenMap 时小地图不是按钮", () => {
    show(READY);
    expect(screen.queryByRole("button", { name: th("loc.ui.hud.minimap.open", { key: hudConfig.keyLabels.map }) })).toBeNull();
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
    expect(within(self).queryByRole("progressbar")).toBeNull();
    expect(screen.getByTestId("hud-arc-hp").textContent).toContain(th("loc.ui.hud.exp.none"));
    expect(screen.getByTestId("hud-exp-value").textContent).toBe(th("loc.ui.hud.exp.none"));
  });

  it("错误：显示错误文案（alert）", () => {
    show({ ...EMPTY_HUD_VIEW, phase: "error", net: "down" });
    const self = screen.getByTestId("hud-self");
    expect(self.getAttribute("role")).toBe("alert");
    expect(self.textContent).toBe(th("loc.ui.hud.error"));
  });

  it("空：没有目标、没有实体点", () => {
    show(READY);
    expect(screen.queryByTestId("hud-target")).toBeNull();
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

  // 最小可点区域 28×28：PC 用鼠标点（DEC-2026-167；手机触控的 44 随手机布局放到 P9）。
  it("可点按钮的槽不小于 28×28", () => {
    show(READY);
    for (const id of ["target-cycle", "settings", "map-zoom-in", "map-world"]) {
      const slot = screen.getByTestId(`hud-slot-${id}`);
      expect(Number(slot.style.getPropertyValue("--hw")), id).toBeGreaterThanOrEqual(28);
      expect(Number(slot.style.getPropertyValue("--hh")), id).toBeGreaterThanOrEqual(28);
    }
  });

  it("技能底座一组带右推标记与常数，聊天框带收高标记（固定像素下窄窗口与矮窗口的两条约束，hud.css 按它们算）", () => {
    show(READY);
    const skill = screen.getByTestId("hud-slot-skill-dock");
    expect(skill.getAttribute("data-push")).toBe("dock");
    expect(Number(skill.style.getPropertyValue("--hpk"))).toBeCloseTo(DOCK_PUSH_K, 6);
    expect(screen.getByTestId("hud-slot-chat").getAttribute("data-cap")).toBe("center");
    expect(screen.getByTestId("hud-slot-minimap").hasAttribute("data-push")).toBe(false);
  });

  it("没有接上的系统入口都置灰（DEC-2026-167：显示 8 个系统按钮，只开放已有的）", () => {
    show(READY);
    const enabled = screen.getAllByRole("button").filter((b) => b.getAttribute("aria-disabled") !== "true" && b.closest("[data-testid='hud-chat']") === null);
    expect(enabled.map((b) => b.getAttribute("aria-label")).sort()).toEqual([th("loc.ui.hud.map.zoom_in"), th("loc.ui.hud.map.zoom_out"), th("loc.ui.hud.target.cycle")].sort());
  });

  it("回城读条（P2-C10）：给了回城状态才出现在技能栏上方的格里", () => {
    show(READY);
    expect(screen.queryByTestId("hud-slot-recall-bar")).toBeNull();
    cleanup();
    show(READY, { recall: { state: "cooldown", cooldownEndsAtMs: 5000 } });
    const slot = screen.getByTestId("hud-slot-recall-bar");
    expect(within(slot).getByTestId("hud-recall")).toBeTruthy();
  });

  it("拾取列表（P2-C13，UI-HUD-004）：给了附近掉落才出现在右下的临时格里；教学白名单不含 loot 时不显示", () => {
    show(READY);
    expect(screen.queryByTestId("hud-slot-loot-list")).toBeNull();
    cleanup();
    const drop = { dropId: "d1", name: "青锋剑", quality: "bao" as const, category: "equipment" as const, count: 1, bound: false, owner: "self" as const, protectUntilMs: null, expiresAtMs: 99_000, highValue: false, riskSoul: false };
    const loot = { view: { phase: "ready" as const, drops: [drop], bagFull: false, pending: [], notices: [] }, onPick: vi.fn(), onPickAll: vi.fn() };
    show(READY, { loot });
    expect(within(screen.getByTestId("hud-slot-loot-list")).getByTestId("loot-row-d1")).toBeTruthy();
    cleanup();
    show(READY, { loot, visibleElements: ["self"] });
    expect(screen.queryByTestId("hud-slot-loot-list")).toBeNull();
  });

  it("拾取提示格不拦点地（2026-12-25 实机：技能栏正上方 320×96 的空提示格吞掉点击，往下方点地走不动，山海城西南门走不过去）", () => {
    const source = { read: () => ({ phase: "ready" as const, drops: [], bagFull: false, pending: [], notices: [] }), gains: () => [], onPick: vi.fn(), onPickAll: vi.fn() };
    show(READY, { loot: source });
    expect(screen.getByTestId("hud-slot-pickup-toasts").getAttribute("data-active")).toBe("false");
  });

  it("任务追踪始终带“任务”标题面板，空状态放在面板里", () => {
    const tracker = { phase: "ready" as const, entries: [], navigatingId: null, navigationFailed: false };
    show(READY, { questTracker: { tracker, onNavigate: vi.fn() } });
    const slot = screen.getByTestId("hud-slot-quest-tracker");
    expect(within(slot).getByText(th("loc.ui.hud.quest.title"))).toBeTruthy();
    expect(within(slot).getByText(th("loc.ui.hud.quest.empty"))).toBeTruthy();
  });

  it("任务追踪（P2-C08）：给了追踪数据才显示在左侧中部的格里，点条目报告 onNavigate", () => {
    show(READY);
    expect(screen.queryByTestId("hud-slot-quest-tracker")).toBeNull();
    cleanup();
    const onNavigate = vi.fn();
    const tracker = { phase: "ready" as const, entries: [{ questId: "q1", titleKey: "loc.x.t", objectiveKey: "loc.x.o", current: 1, required: 2, submittable: false }], navigatingId: null, navigationFailed: false };
    show(READY, { questTracker: { tracker, onNavigate } });
    const slot = screen.getByTestId("hud-slot-quest-tracker");
    expect(slot.getAttribute("data-anchor")).toBe(HUD_LAYOUT.find((r) => r.id === "quest-tracker")?.anchor);
    fireEvent.click(within(slot).getByTestId("hud-quest-entry"));
    expect(onNavigate).toHaveBeenCalledWith("q1");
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

const link = (over: Partial<HudLink>): HudLink => ({ ...IDLE_LINK, ...over });
const DEAD_SELF = { ...READY.self!, hp: 0, alive: false };
const DEATH: HudDeath = { remainingSec: 0, canRespawn: true, pending: false, failure: null, pointNameKey: "", killer: null };
const dead = (death: Partial<HudDeath> = {}, over: Partial<HudView> = {}): HudView => ({
  ...READY,
  self: DEAD_SELF,
  canCycle: false,
  death: { ...DEATH, ...death },
  ...over,
});

describe("UI-HUD-006 死亡与复活", () => {
  it("活着时不显示死亡界面", () => {
    show(READY);
    expect(screen.queryByTestId("hud-death")).toBeNull();
  });

  it("倒下后显示复活点与“本阶段没有死亡损失”，复活点旁有复活图标", () => {
    show(dead());
    const panel = screen.getByTestId("hud-death");
    expect(panel.getAttribute("role")).toBe("dialog");
    expect(within(panel).getByText(th("loc.ui.hud.death.title"))).toBeTruthy();
    const point = within(panel).getByTestId("hud-death-point");
    expect(point.textContent).toContain(th("loc.ui.hud.death.point"));
    expect(within(point).getByRole("img", { name: th("loc.ui.hud.death.point") })).toBeTruthy();
    expect(within(panel).getByTestId("hud-death-no-loss").textContent).toBe(th("loc.ui.hud.death.no_loss"));
  });

  it("复活点名称取服务端下发的文案键（ISS-157）；键为空时显示通用的“就近复活点”", () => {
    // 文案表里任意已有的键都可当作下发的名称键；这里借怪物名验证“按键取名”。
    show(dead({ pointNameKey: "loc.monster.m101.name" }));
    expect(screen.getByTestId("hud-death-point").textContent).toContain(th("loc.ui.hud.death.point_named", { name: "青丘狐灵" }));
  });

  it("复活按钮可用：点一次发一次复活意图", () => {
    const h = show(dead());
    const btn = screen.getByRole("button", { name: th("loc.ui.hud.death.respawn") });
    expect(btn.getAttribute("data-state")).toBe("idle");
    fireEvent.click(btn);
    expect(h.props.onRespawn).toHaveBeenCalledTimes(1);
  });

  it("复活按钮等待中：请求已发出时不能重复提交", () => {
    const h = show(dead({ pending: true }));
    const btn = screen.getByRole("button", { name: th("loc.ui.hud.death.respawn") });
    expect(btn.getAttribute("data-state")).toBe("pending");
    expect(btn.getAttribute("aria-busy")).toBe("true");
    fireEvent.click(btn);
    expect(h.props.onRespawn).not.toHaveBeenCalled();
  });

  it("复活按钮错误：显示服务端拒绝的原因，仍可再点", () => {
    const h = show(dead({ failure: "还不能复活" }));
    const btn = screen.getByRole("button", { name: th("loc.ui.hud.death.respawn") });
    expect(btn.getAttribute("data-state")).toBe("error");
    expect(screen.getByRole("alert").textContent).toBe("还不能复活");
    fireEvent.click(btn);
    expect(h.props.onRespawn).toHaveBeenCalledTimes(1);
  });

  it("复活按钮禁用（倒计时）：显示还剩几秒，点击不发意图；倒计时走完后可用", () => {
    const h = show(dead({ remainingSec: 3, canRespawn: false }));
    const btn = screen.getByRole("button", { name: th("loc.ui.hud.death.respawn") });
    expect(btn.getAttribute("data-state")).toBe("disabled");
    expect(screen.getByText(th("loc.ui.hud.death.countdown", { seconds: 3 }))).toBeTruthy();
    fireEvent.click(btn);
    expect(h.props.onRespawn).not.toHaveBeenCalled();
    h.set(dead({ remainingSec: 0, canRespawn: true }));
    h.tick(100);
    expect(screen.getByRole("button", { name: th("loc.ui.hud.death.respawn") }).getAttribute("data-state")).toBe("idle");
  });

  it("复活按钮禁用（断网）：重连中说明原因，不发意图", () => {
    const h = show(dead({}, { net: "reconnecting", link: link({ attempt: 1 }) }));
    const btn = screen.getByRole("button", { name: th("loc.ui.hud.death.respawn") });
    expect(btn.getAttribute("data-state")).toBe("disabled");
    expect(screen.getByText(th("loc.ui.hud.death.offline"))).toBeTruthy();
    fireEvent.click(btn);
    expect(h.props.onRespawn).not.toHaveBeenCalled();
  });

  it("复活生效（展示数据里不再有 death）后界面消失", () => {
    const h = show(dead());
    h.set(READY);
    h.tick(100);
    expect(screen.queryByTestId("hud-death")).toBeNull();
  });
});

describe("UI-HUD-009 网络状态", () => {
  it("服务端已部署新版本（重连后构建号变了）：顶部提示“有新版本，点击刷新”，不挡操作；点它调用 onReload，不自动刷新", () => {
    const onReload = vi.fn();
    show({ ...READY, link: link({ newBuild: true }) }, { onReload });
    const banner = screen.getByTestId("hud-update-banner");
    expect(banner.textContent).toContain(th("loc.ui.hud.net.new_build"));
    expect(onReload).not.toHaveBeenCalled();
    fireEvent.click(within(banner).getByRole("button"));
    expect(onReload).toHaveBeenCalledTimes(1);
  });

  it("没有新版本时不显示更新提示", () => {
    show(READY);
    expect(screen.queryByTestId("hud-update-banner")).toBeNull();
  });

  it("正常与弱网：图标旁显示真实延迟，没有横幅", () => {
    show({ ...READY, link: link({ rttMs: 42 }) });
    expect(screen.getByTestId("hud-net-rtt").textContent).toBe(th("loc.ui.hud.net.rtt", { ms: 42 }));
    expect(screen.queryByTestId("hud-net-banner")).toBeNull();
    cleanup();
    show({ ...READY, net: "weak", link: link({ rttMs: 420 }) });
    expect(screen.getByTestId("hud-net-rtt").textContent).toBe(th("loc.ui.hud.net.rtt", { ms: 420 }));
    expect(screen.queryByTestId("hud-net-banner")).toBeNull();
  });

  it("没测到延迟时显示“—”（信号格旁）", () => {
    show(READY);
    expect(screen.getByTestId("hud-net-rtt").textContent).toBe(th("loc.ui.hud.net.unknown"));
  });

  it("重连中：横幅显示第几次重连，没有重试按钮", () => {
    show({ ...READY, net: "reconnecting", link: link({ attempt: 2 }) });
    const banner = screen.getByTestId("hud-net-banner");
    expect(banner.getAttribute("role")).toBe("status");
    expect(banner.textContent).toContain(th("loc.ui.hud.net.banner_reconnecting", { attempt: 2 }));
    expect(within(banner).queryByRole("button")).toBeNull();
  });

  it("已断开且自动重连已放弃：横幅带重试按钮，点击调用重试", () => {
    const h = show({ ...READY, net: "down", link: link({ canRetry: true, attempt: 6 }) });
    const banner = screen.getByTestId("hud-net-banner");
    expect(banner.textContent).toContain(th("loc.ui.hud.net.banner_down"));
    fireEvent.click(within(banner).getByRole("button", { name: th("loc.ui.hud.net.retry") }));
    expect(h.props.onRetryNet).toHaveBeenCalledTimes(1);
  });

  it("已断开但不能重试（例如版本不兼容）：只说明状态", () => {
    show({ ...READY, net: "down", link: link({ canRetry: false }) });
    expect(within(screen.getByTestId("hud-net-banner")).queryByRole("button")).toBeNull();
  });

  it("恢复在线后横幅消失", () => {
    const h = show({ ...READY, net: "reconnecting", link: link({ attempt: 1 }) });
    h.set({ ...READY, link: link({ rttMs: 30 }) });
    h.tick(100);
    expect(screen.queryByTestId("hud-net-banner")).toBeNull();
  });

  it("网络档位变化时发 client.network.changed（from、to、rtt、重连次数）；loss 暂无来源，上报 null", () => {
    const telemetry = createBufferedTelemetry();
    const h = show(READY, { telemetry });
    h.set({ ...READY, net: "reconnecting", link: link({ attempt: 1 }) });
    h.tick(100);
    h.set({ ...READY, net: "ok", link: link({ rttMs: 55 }) });
    h.tick(100);
    const events = telemetry.recent().filter((e) => e.name === "client.network.changed");
    expect(events).toEqual([
      { name: "client.network.changed", from: "ok", to: "reconnecting", rtt_ms: null, loss: null, reconnect: 1 },
      { name: "client.network.changed", from: "reconnecting", to: "ok", rtt_ms: 55, loss: null, reconnect: 0 },
    ]);
  });

  it("死亡界面与网络横幅出现时各发一次界面打开事件", () => {
    const telemetry = createBufferedTelemetry();
    const h = show(dead(), { telemetry });
    h.set(dead({}, { net: "reconnecting", link: link({ attempt: 1 }) }));
    h.tick(100);
    h.tick(100);
    const opened = telemetry.recent().flatMap((e) => (e.name === "ui.screen.opened" ? [e.screen_id] : []));
    expect(opened.filter((id) => id === "UI-HUD-006")).toHaveLength(1);
    expect(opened.filter((id) => id === "UI-HUD-009")).toHaveLength(1);
  });
});

describe("被顶号与登录失效", () => {
  it("被顶号：显示“已在其他设备登录”，只有返回登录一个出口", () => {
    const h = show({ ...READY, net: "down", link: link({ lost: "taken-over" }) });
    const box = screen.getByTestId("hud-lost");
    expect(box.getAttribute("role")).toBe("alertdialog");
    expect(within(box).getByText(th("loc.ui.hud.net.taken_over"))).toBeTruthy();
    expect(within(box).getByText(th("loc.ui.hud.net.taken_over_hint"))).toBeTruthy();
    expect(within(box).queryByRole("button", { name: th("loc.ui.hud.net.retry") })).toBeNull();
    fireEvent.click(within(box).getByRole("button", { name: th("loc.ui.hud.net.back_login") }));
    expect(h.props.onBackToLogin).toHaveBeenCalledTimes(1);
  });

  it("同一会话在另一个窗口连接：提示已在另一个窗口连接，不自动重连", () => {
    show({ ...READY, net: "down", link: link({ lost: "other-window" }) });
    const box = screen.getByTestId("hud-lost");
    expect(within(box).getByText(th("loc.ui.hud.net.other_window"))).toBeTruthy();
    expect(within(box).getByText(th("loc.ui.hud.net.other_window_hint"))).toBeTruthy();
    expect(within(box).queryByRole("button", { name: th("loc.ui.hud.net.retry") })).toBeNull();
  });

  it("登录失效：另一段文案，同样回登录页", () => {
    show({ ...READY, net: "down", link: link({ lost: "session-ended" }) });
    expect(within(screen.getByTestId("hud-lost")).getByText(th("loc.ui.hud.net.session_ended"))).toBeTruthy();
  });

  it("被顶号时不再显示普通断线横幅与死亡界面，避免两层互相遮挡", () => {
    show(dead({}, { net: "down", link: link({ lost: "taken-over" }) }));
    expect(screen.queryByTestId("hud-net-banner")).toBeNull();
    expect(screen.queryByTestId("hud-death")).toBeNull();
    expect(screen.getByTestId("hud-lost")).toBeTruthy();
  });
});

const SKILL: HudSkill = {
  skillId: "qmj_a1",
  slot: "s1",
  tip: NO_SKILL_TIP,
  name: "破军斩",
  aimKind: "direction",
  shape: { kind: "sector", radiusM: 2.5, angleDeg: 90 },
  rangeM: 2.5,
  unlocked: true,
  cooldownLeftMs: 0,
  cooldownTotalMs: 5000,
  resourceShort: false,
  noTarget: false,
  outOfRange: false, offensive: true,
  baseCooldownMs: 5000,
};
const WITH_SKILLS: HudView = { ...READY, skillBar: { ...EMPTY_SKILL_BAR, skills: [{ ...SKILL, skillId: "qmj_a0", slot: "basic", name: "御剑普攻", aimKind: "target" }, SKILL] } };

describe("UI-HUD-003 技能区接入 HUD", () => {
  it("技能键在底部居中的技能栏格子里（PC，P1-C18），没有药品与神通位", () => {
    show(WITH_SKILLS);
    expect(screen.getByTestId("hud-slot-skill-basic").getAttribute("data-anchor")).toBe("bottom-center");
    expect(within(screen.getByTestId("hud-slot-skill-1")).getByRole("button", { name: "破军斩" })).toBeTruthy();
    // 没装配的门派位显示锁定空槽（P1 界面打磨），不是不显示；药品与神通位仍没有。
    expect(within(screen.getByTestId("hud-slot-skill-2")).getByTestId("skill-slot-empty-s2")).toBeTruthy();
    expect(screen.queryByTestId(/^hud-slot-(potion|soul)/u)).toBeNull();
  });

  it("安全区内攻击技能键禁用并显示“安全区”原因，非攻击技能照常可用；离开安全区恢复", () => {
    const buff = { ...SKILL, skillId: "qmj_b1", slot: "s2" as const, name: "护体", aimKind: "self" as const, offensive: false };
    const view: HudView = { ...WITH_SKILLS, skillBar: { ...WITH_SKILLS.skillBar, skills: [...WITH_SKILLS.skillBar.skills, buff] } };
    const h = show({ ...view, self: { ...view.self!, inSafeZone: true } });
    expect(screen.getByTestId("skill-key-qmj_a1").getAttribute("data-state")).toBe("safe-zone");
    expect(screen.getByTestId("skill-key-qmj_b1").getAttribute("data-state")).toBe("ready");
    fireEvent.click(screen.getByTestId("skill-key-qmj_a1"), { detail: 0 });
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.skill.safe_zone"));
    expect(h.props.onCast).not.toHaveBeenCalled();
    h.set(view);
    h.tick(100);
    expect(screen.getByTestId("skill-key-qmj_a1").getAttribute("data-state")).toBe("ready");
  });

  it("重连中所有技能键禁用并说明原因；重连成功后恢复，不再显示禁用原因", () => {
    const h = show(WITH_SKILLS);
    h.set({ ...WITH_SKILLS, net: "reconnecting" });
    h.tick(100);
    for (const id of ["qmj_a0", "qmj_a1"]) expect(screen.getByTestId(`skill-key-${id}`).getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(screen.getByTestId("skill-key-qmj_a1"), { detail: 0 });
    expect(screen.getByTestId("hud-reason").textContent).toBe(th("loc.ui.hud.skill.net_locked"));
    expect(h.props.onCast).not.toHaveBeenCalled();
    h.set({ ...WITH_SKILLS, net: "down" });
    h.tick(100);
    expect(screen.getByTestId("skill-key-qmj_a1").getAttribute("data-state")).toBe("net-locked");
    h.set(WITH_SKILLS);
    h.tick(100);
    expect(screen.getByTestId("skill-key-qmj_a1").getAttribute("data-state")).toBe("ready");
  });

  it("重连成功后冷却显示与新快照里的到期时间一致（以新的展示数据为准，不沿用断线前的倒计时）", () => {
    const cooling = (leftMs: number): HudView => ({ ...WITH_SKILLS, skillBar: { ...WITH_SKILLS.skillBar, skills: [WITH_SKILLS.skillBar.skills[0]!, { ...SKILL, cooldownLeftMs: leftMs }] } });
    const h = show(cooling(4000));
    expect(screen.getByTestId("skill-cd-qmj_a1").textContent).toBe("4");
    h.set({ ...cooling(4000), net: "reconnecting" });
    h.tick(100);
    expect(screen.getByTestId("skill-key-qmj_a1").getAttribute("data-state")).toBe("net-locked");
    // 重连后新快照里这个技能还剩 1.5 秒。
    h.set(cooling(1500));
    h.tick(100);
    expect(screen.getByTestId("skill-cd-qmj_a1").textContent).toBe("2");
    h.set(cooling(0));
    h.tick(100);
    expect(screen.queryByTestId("skill-cd-qmj_a1")).toBeNull();
  });

  it("按键的施放意图与指向预览原样交给世界侧", () => {
    const h = show(WITH_SKILLS);
    fireEvent.click(screen.getByTestId("skill-key-qmj_a1"), { detail: 0 });
    expect(h.props.onCast).toHaveBeenCalledWith({ skillId: "qmj_a1", aim: { kind: "quick" } });
  });

  it("加载中显示技能加载提示，没有技能键", () => {
    show(EMPTY_HUD_VIEW);
    expect(screen.getByTestId("hud-skill-note").textContent).toBe(th("loc.ui.hud.skill.loading"));
  });
});

describe("可见元素白名单（P2-C09 强制教学）", () => {
  const key = (skillId: string, slot: HudSkill["slot"]): HudSkill => ({
    tip: NO_SKILL_TIP,
    skillId,
    slot,
    name: skillId,
    aimKind: "target",
    shape: { kind: "single" },
    rangeM: 2,
    unlocked: true,
    cooldownLeftMs: 0,
    cooldownTotalMs: 0,
    resourceShort: false,
    noTarget: false,
    outOfRange: false, offensive: true,
    baseCooldownMs: 0,
  });
  const SKILLED: HudView = { ...READY, target: TARGET, skillBar: { ...EMPTY_SKILL_BAR, skills: [key("a0", "basic"), key("a1", "s1")] } };
  const ALWAYS = ["self", "target", "target-cycle", "minimap", "map-name", "map-info", "map-zoom-in", "settings", "net", "hp-arc", "mp-arc"];

  it("不给白名单时全部显示（现有行为不变）", () => {
    show(SKILLED);
    for (const id of ALWAYS) expect(screen.queryByTestId(`hud-slot-${id}`), id).not.toBeNull();
    expect(screen.getByTestId("skill-key-a0")).toBeTruthy();
    expect(screen.getByTestId("skill-key-a1")).toBeTruthy();
  });

  it("空白名单（强制教学第一步）：自身框、目标框、小地图、按钮、技能栏都不显示", () => {
    show(SKILLED, { visibleElements: [] });
    for (const id of ALWAYS) expect(screen.queryByTestId(`hud-slot-${id}`), id).toBeNull();
    expect(screen.queryByTestId("skill-key-a0")).toBeNull();
    expect(screen.queryByTestId("skill-key-a1")).toBeNull();
    expect(screen.queryAllByTestId(/^skill-slot-empty-/u)).toEqual([]);
  });

  it("只给自身、目标与普攻：门派技能键与锁定空槽不显示", () => {
    show(SKILLED, { visibleElements: ["self", "target", "skill-basic"] });
    expect(screen.getByTestId("hud-slot-self")).toBeTruthy();
    expect(screen.getByTestId("hud-slot-target")).toBeTruthy();
    expect(screen.queryByTestId("hud-slot-minimap")).toBeNull();
    expect(screen.getByTestId("skill-key-a0")).toBeTruthy();
    expect(screen.queryByTestId("skill-key-a1")).toBeNull();
    expect(screen.queryAllByTestId(/^skill-slot-empty-/u)).toEqual([]);
  });

  it("隐藏任务追踪时即使给了追踪数据也不显示", () => {
    const tracker = { phase: "ready" as const, entries: [], navigatingId: null, navigationFailed: false };
    show(READY, { questTracker: { tracker, onNavigate: vi.fn() }, visibleElements: ["self"] });
    expect(screen.queryByTestId("hud-slot-quest-tracker")).toBeNull();
  });

  it("聊天框与经验条按教学白名单显示（chat、exp，裁决 2026-12-02）", () => {
    show(SKILLED, { visibleElements: ["self", "settings"] });
    expect(screen.queryByTestId("hud-slot-chat")).toBeNull();
    expect(screen.queryByTestId("hud-slot-exp")).toBeNull();
    expect(screen.getByTestId("hud-slot-settings")).toBeTruthy();
    cleanup();
    show(SKILLED, { visibleElements: ["chat", "exp"] });
    expect(screen.getByTestId("hud-slot-chat")).toBeTruthy();
    expect(screen.getByTestId("hud-slot-exp")).toBeTruthy();
  });

  // 强制教学第 3 步放出背包（后端 2026-12-25：HUD 元素 bag）：只显示背包按钮，其余系统按钮仍收起；settings 照旧显示整排。
  it("bag 只放出背包按钮", () => {
    show(SKILLED, { visibleElements: ["self", "bag"] });
    expect(screen.getByTestId("hud-slot-sys-bag")).toBeTruthy();
    expect(screen.queryByTestId("hud-slot-sys-character")).toBeNull();
    expect(screen.queryByTestId("hud-slot-settings")).toBeNull();
    cleanup();
    show(SKILLED, { visibleElements: ["settings"] });
    expect(screen.getByTestId("hud-slot-sys-bag")).toBeTruthy();
    expect(screen.getByTestId("hud-slot-sys-character")).toBeTruthy();
  });

  it("聊天框尺寸取角色存过的值（窗口规格 9）：格子按它定宽高、不再按 20% 封顶；窗口缩小时收回合法范围", () => {
    const saved = { w: 520, h: 400 };
    const store = { load: () => saved, save: vi.fn() };
    window.innerWidth = 1920;
    window.innerHeight = 1080;
    show(SKILLED, { chatSize: store });
    const slot = screen.getByTestId("hud-slot-chat");
    expect(slot.style.getPropertyValue("--hw")).toBe("520");
    expect(slot.style.getPropertyValue("--hh")).toBe("400");
    expect(slot.dataset["cap"]).toBeUndefined();
    act(() => {
      window.innerWidth = 1280;
      window.innerHeight = 720;
      window.dispatchEvent(new Event("resize"));
    });
    expect(Number(screen.getByTestId("hud-slot-chat").style.getPropertyValue("--hw"))).toBeLessThanOrEqual(360);
    expect(Number(screen.getByTestId("hud-slot-chat").style.getPropertyValue("--hh"))).toBeLessThanOrEqual(360);
  });

  // 总指挥 2026-12-29：1280 下首领条与目标框加状态格横向交叉，下移到它们下沿以下；1920 不动。
  it("首领条：1280 有目标时下移并标 data-boss-low，1920 时在原位", () => {
    const bossBar = { id: "90", name: "", templateId: "m108", hp: 6200, hpMax: 10000, boss: { phaseIndex: 0, phaseCount: 1, thresholdsBps: [], castingSkillId: "", contribution: { bps: 0, thresholdBps: 300, eligible: false } } };
    window.innerWidth = 1280;
    window.innerHeight = 720;
    show({ ...READY, target: TARGET, bossBar });
    const low = screen.getByTestId("hud-slot-boss-bar");
    expect(low.dataset["bossLow"]).toBe("true");
    expect(Number(low.style.getPropertyValue("--hy"))).toBeGreaterThan(rectById("boss-bar").y);
    act(() => {
      window.innerWidth = 1920;
      window.innerHeight = 1080;
      window.dispatchEvent(new Event("resize"));
    });
    const high = screen.getByTestId("hud-slot-boss-bar");
    expect(high.dataset["bossLow"]).toBeUndefined();
    expect(Number(high.style.getPropertyValue("--hy"))).toBe(rectById("boss-bar").y);
  });

  it("技能底座是 SVG 画的外形（上缘中间略高的弧形加金线），不是扁平方框", () => {
    show(SKILLED);
    const dock = screen.getByTestId("hud-slot-skill-dock");
    expect(dock.querySelector("svg [data-part='dock-body']")).not.toBeNull();
    expect(dock.querySelector("svg [data-part='dock-rim']")).not.toBeNull();
  });

  it("断线横幅不受白名单影响：任何时候都显示", () => {
    show({ ...READY, net: "reconnecting", link: { ...IDLE_LINK, attempt: 1 } }, { visibleElements: [] });
    expect(screen.getByTestId("hud-slot-net-banner")).toBeTruthy();
  });
});

describe("UI-HUD-006 击杀者（界面改造第四步）", () => {
  it("有击杀者时标题下写“被 某某 击倒”（怪物名按模板取文案）", () => {
    show(dead({ killer: { kind: "monster", name: "", templateId: "m101" } }));
    expect(screen.getByTestId("hud-death-killer").textContent).toBe(th("loc.ui.hud.death.killed_by", { name: "青丘狐灵" }));
  });
  it("没有击杀者（环境致死、不在视野里）不写这一行", () => {
    show(dead());
    expect(screen.queryByTestId("hud-death-killer")).toBeNull();
  });
});
