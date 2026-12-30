import { lateCopyReady } from "../i18n/world-copy";
import { mockMapIdFrom } from "./mock-map";
import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactElement } from "react";
import { IDLE_LINK, type HudMapMark, type HudMapShape, type HudView } from "../app/panels/hud/hud-types";
import { seenWaystonesOf } from "../app/panels/map/server-map-view";
import type { ServerMapSource } from "../app/panels/map/GameMapWindow";
import { minimapMarksFor, watchMinimapMarks } from "./minimap-marks";
import { lookupCopy, t } from "../i18n";
import { watchPushedErrors } from "./pushed-errors";
import { watchTalismanStash } from "./talisman-stash";
import { createBufferedTelemetry } from "../telemetry/ui-events";
import { HitVignette } from "./HitVignette";
import { cssNumbers } from "../ui/css-vars";
import { Toast } from "../ui/Toast";
import { debugRequested, isDebugHotkey, ZONES_DEFAULT } from "./debug-mode";
import type { DebugStats } from "./DebugPanel";
import type { WorldFeed } from "./feed";
import type { JoystickState } from "./input/joystick";
import { withDevSpawn } from "./dev-spawn";
import { loadBake } from "./load-bake";
import { watchMapSwitch } from "./map-switch";
import { browserWorldRecoverStorage, writeWorldRecover } from "../app/panels/roster/world-recover";
import { resolveFeedSource } from "./feed-source";
import { LOGOUT_HASH, SESSION_ENDED_HASH } from "../app/account/session-ended";
import { takeHandoff, type WorldHandoff } from "./handoff";
import { createChatSizeStore, type ChatSizeStore } from "../app/panels/hud/chat-size";
import { browserHotbarStorage, type HotbarStore } from "../app/panels/hud/hotbar-layout";
import { useWorldHotbar } from "./use-world-hotbar";
import netConfig from "./net-config.json";
import { describeError } from "../net";
import { renderHudIcon } from "./hud-icon";
import { mapShapeOf, readHudView, readNet } from "./hud-source";
import type { BakedMap } from "./predict";
import { watchReenter } from "./reenter";
import { createRespawnController, type RespawnController } from "./respawn";
import { setNameCopy } from "./scene/overhead-label";
import { readDocumentDamagePalette, readDocumentLootPalette, readDocumentPalette } from "./scene/palette";
import { createPersonalDropTracker, personalDropOf, groundLootReader } from "./ground-loot";
import { lootWorldCopy } from "../app/panels/loot/loot-world-copy";
import lootConfig from "../app/panels/loot/loot-config.json";
import { createWorldSession, type SessionDeps, type SessionNotice, type WorldSession } from "./session";
import { createTutorialCommands, type TutorialCommands } from "./tutorial-commands";
import { useWorldTutorial, type TutorialSource } from "./use-world-tutorial";
import { projectMarker, TUTORIAL_LAYER_UNIT_PX } from "./tutorial-marker";
import { createServerAccountSettings } from "../app/panels/settings/server-account-settings";
import { browserSettingsStorage, createDeviceSettingsStore, createLocalAccountSettingsStore } from "../app/panels/settings/settings-store";
import { createSettingsLink, linkSessionOf } from "./settings-link";
import { createWorldHotbar, type WorldHotbar } from "./world-hotbar";
import { createKeymapStore } from "../app/keymap/keymap-store";
import { HudKeysContext, hudKeysOf } from "../app/panels/hud/hud-keys";
import { activeFrame, activePreset, subscribeFrame } from "./camera-frame";
import { bindWorldDisplay, type WorldDisplayTarget } from "./display-settings";
import { bindWorldControls } from "./world-controls";
import { useGameWindows } from "./GameWindows";
import { useNpcFlow } from "./npc/use-npc-flow";
import { talkingNpcOf } from "./npc/npc-talking";
import type { NpcPhase } from "./npc/npc-interaction";
import { skillBarTop, WINDOW_SIZE, windowOrigin, windowScale } from "../app/panels/window-layout";
import npcConfig from "./npc/npc-config.json";
import { npcMenuOrigin } from "./npc/npc-menu-place";
import { NO_ASSET_WINDOWS, worldSystemHandlers } from "./asset-windows";
import { questLiveReader } from "./quest-live";
import { regionBossRowsOf } from "./region-boss-rows";
import type { RegionBossRow } from "../app/panels/map/map-model";
import { emptyHudOf } from "./tutorial-empty";
import type { QuestNav, QuestNavState } from "./quest-nav";
import { createInteractCommands, type InteractCommands } from "./interact/interact-commands";
import { INTERACT_NEAR_M, nearestInteract, pendingInteractIds } from "./interact/interact-model";
import type { InteractSource } from "./interact/WorldInteract";
import { createWorldAssets, itemName, type WorldAssets } from "./world-assets";
import { createWorldLoot, type WorldLoot } from "./loot-wiring";
import type { LootSource } from "../app/panels/loot/ConnectedLootList";
import { systemMenuShown } from "../app/panels/system-menu/menu-visibility";
import { createChatFeed, type ChatFeed } from "./chat-source";
import hudConfig from "../app/panels/hud/hud-config.json";
import { HudLayoutProvider } from "../app/panels/hud/hud-layout-context";
import { createHudLayoutStore } from "./hud-layout-store";
import type { PositionMm } from "../state/world/types";
import "./world.css";

/** HUD 单独分包，世界页加载完场景后才取（P1-C09）。 */
const Hud = lazy(() => import("../app/panels/hud/Hud"));
const HudLayoutEditing = lazy(() => import("./HudLayoutEditing"));
const WorldTutorial = lazy(() => import("./WorldTutorial"));
const GameWindows = lazy(() => import("./GameWindowsLayer"));
const WorldInteract = lazy(() => import("./interact/WorldInteract").then((m) => ({ default: m.WorldInteract })));
/** NPC 服务菜单（P2-C14）单独分包，点 NPC 后才取。 */
const ConnectedNpcMenu = lazy(() => import("../app/panels/npc/ConnectedNpcMenu"));
const SystemMenu = lazy(() => import("../app/panels/system-menu/SystemMenu").then((m) => ({ default: m.SystemMenu })));

/** 调试面板只在开发构建里存在：正式构建时开关是常量 false，这个动态导入连同面板整块被丢弃。 */
const DebugPanel = __SHJ_DEV_PAGES__ ? lazy(() => import("./DebugPanel")) : null;

/** 模拟源只在开发构建里存在：正式构建时开关是常量 false，这个动态导入连同模拟源整块被丢弃。 */
const loadMock = __SHJ_DEV_PAGES__
  ? (bake: BakedMap, count: number): Promise<WorldFeed> => import("./mock-feed").then((m) => m.createMockFeed(bake, count, mockOptions()))
  : null;

/** 开发构建：#/world?around=8 把模拟怪物放在自己身边 8 米内（镜头比选截图用）。 */
function mockOptions(): { aroundSelfM?: number } {
  const around = Number(new URLSearchParams(window.location.hash.split("?")[1] ?? "").get("around"));
  return Number.isFinite(around) && around > 0 ? { aroundSelfM: around } : {};
}

/** 没有快照可用时的默认地图；P1 只有青丘外围一张图。 */
const MAP_ID = "w01";
/** 模拟源的怪物数（看帧率用）：默认、上限、步长。可用 #/world?units=200 指定初值。 */
const UNITS_DEFAULT = 20;
const UNITS_MAX = 400;
const UNITS_STEP = 10;

function initialUnits(): number {
  const q = new URLSearchParams(window.location.hash.split("?")[1] ?? "");
  const n = Number(q.get("units"));
  return Number.isInteger(n) && n >= 0 && n <= UNITS_MAX ? n : UNITS_DEFAULT;
}
const NOTICE_MS = 2500;
/** 资产命令带的客户端构建标识（与账号层同一取法）。 */
const CLIENT_BUILD = __SHJ_ASSET_BUILD__ ?? "dev";

/** 任务追踪（方案 C 左侧中部）：没有资产会话（模拟源）时给空列表，HUD 显示追踪组件自己的空状态；真实连接取 assets.questLive。 */
const NO_QUESTS = questLiveReader(() => null)();
const NO_NAVIGATE = (): void => undefined;
const NO_NAV: QuestNavState = { navigatingId: null, failed: false };

interface HudWiring {
  readonly read: () => HudView;
  readonly map: HudMapShape;
  readonly bake: BakedMap;
  /** 小地图的地点标记（营地、区域出口），取当前地图的烘焙数据。 */
  readonly marks: readonly HudMapMark[];
  readonly respawn: () => void;
  readonly retryNet: () => void;
  /** 聊天框的本地消息（服务端事件整理成的系统与战斗消息）。 */
  readonly chat: ChatFeed;
  /** 拾取列表（P2-C13）：真实连接里才有。 */
  readonly loot: LootSource | null;
  /** 任务追踪导航（点追踪条目走向目标）。 */
  readonly questNav: QuestNav;
  /** 新手引导的当前一步（P2-B15）与世界标记投影。 */
  readonly tutorial: TutorialSource;
}

/** 被顶号或登录失效后回登录页：带“会话已结束”标记，账号入口据此清掉旧会话（P1-C14 第 16 步）。 */
/** NPC 菜单打开在 NPC 旁边（总指挥 2026-12-08）；NPC 不在屏幕上时用默认落点。 */
function npcMenuAt(phase: NpcPhase, session: Pick<WorldSession, "screenOf"> | null): { x: number; y: number } {
  const view = { width: window.innerWidth, height: window.innerHeight };
  const at = phase.kind === "idle" || session === null ? null : session.screenOf(phase.npcId, npcConfig.anchorHeightM);
  // 窗口整体按视口缩放（巡检 2026-12-29）：菜单贴 NPC 放时按缩放后的屏幕大小算。
  const scale = windowScale(view);
  const menu = { width: WINDOW_SIZE.npc.w * scale, height: WINDOW_SIZE.npc.h * scale };
  return npcMenuOrigin(at, menu, view, npcConfig.menuGapPx, skillBarTop(view)) ?? windowOrigin("npc", view);
}

const BACK_TO_LOGIN_HASH = SESSION_ENDED_HASH;
const NOTICE_COPY = {
  unreachable: "loc.ui.world.unreachable",
  "path-failed": "loc.ui.world.path_failed",
  "target-too-far": "loc.ui.world.target_too_far",
  "map-mismatch": "loc.ui.world.map_mismatch",
} as const satisfies Record<SessionNotice, string>;

/** 开发构建里 URL 带 ?cam= 时（镜头比选截图）以它为准，设置里的镜头档位不覆盖。 */
function camOverridden(): boolean {
  return __SHJ_DEV_PAGES__ && new URLSearchParams(window.location.hash.split("?")[1] ?? "").has("cam");
}

/** 设置里的设备项推给世界层；URL 指定了镜头档位时不改镜头。 */
function displayTarget(target: WorldDisplayTarget): WorldDisplayTarget {
  return camOverridden() ? { ...target, setCameraPreset: () => undefined } : target;
}

/** 当前镜头档位与画框宽度，挂在世界页根元素上（e2e 读它判断换档是否生效）。 */
function useCameraAttrs(): { readonly "data-camera-preset": string; readonly "data-frame-width": number } {
  const preset = useSyncExternalStore(subscribeFrame, activePreset);
  return { "data-camera-preset": preset, "data-frame-width": Math.round(activeFrame().width) };
}

/** 世界页的短暂提示：会话提示按提示种类取文案，服务端错误码已换成文案后传入。 */
/** 世界页提示的样式：默认“注意”，回城落地这类成功消息用 success。 */
type NoticeKind = "warn" | "success";

function useNotice(): [{ readonly text: string; readonly kind: NoticeKind } | null, (n: SessionNotice) => void, (text: string, kind?: NoticeKind) => void] {
  const [notice, setNotice] = useState<{ readonly text: string; readonly kind: NoticeKind } | null>(null);
  const timer = useRef(0);
  const showText = (text: string, kind: NoticeKind = "warn"): void => {
    setNotice({ text, kind });
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setNotice(null), NOTICE_MS);
  };
  return [notice, (n) => showText(t(NOTICE_COPY[n])), showText];
}

// 世界模块（懒加载，PixiJS 只在这个分包里）。数据源：从选角“进入”交接来的真实下行（同一个 NetClient，
// 首个快照已入状态层）；没有交接时只有开发构建可以用模拟源，正式构建提示回选角页（P1-C16）。
export default function WorldPage(): ReactElement {
  /** 自己受击的红晕触发（手感裁定⑤）；由 HitVignette 绑定。 */
  const hitRef = useRef<() => void>(() => undefined);
  const bindHit = useCallback((trigger: () => void) => {
    hitRef.current = trigger;
  }, []);
  const hostRef = useRef<HTMLDivElement>(null);
  const baseRef = useRef<HTMLDivElement>(null);
  const knobRef = useRef<HTMLDivElement>(null);
  const [probe, setProbe] = useState<(() => DebugStats) | null>(null);
  const [debugOn, setDebugOn] = useState(() => __SHJ_DEV_PAGES__ && debugRequested(window.location.hash, window.location.search));
  const [stick, setStick] = useState<JoystickState | null>(null);
  const [failed, setFailed] = useState(false);
  const [noSession, setNoSession] = useState(false);
  const [simulated, setSimulated] = useState(false);
  const [notice, showNotice, showNoticeText] = useNotice();
  const [units, setUnits] = useState(initialUnits);
  const [zones, setZones] = useState(ZONES_DEFAULT);
  const [hud, setHud] = useState<HudWiring | null>(null);
  const [assets, setAssets] = useState<WorldAssets | null>(null);
  const [hotbarStore, setHotbarStore] = useState<HotbarStore | null>(null);
  const [chatSizeStore, setChatSizeStore] = useState<ChatSizeStore | null>(null);
  const hotbar = useWorldHotbar(assets, hotbarStore);
  const [tutorial, setTutorial] = useState<TutorialCommands | null>(null);
  const [interact, setInteract] = useState<InteractCommands | null>(null);
  const [reenterFailure, setReenterFailure] = useState<string | null>(null);
  const refreshers = useRef(new Set<() => void>());
  const telemetry = useMemo(() => createBufferedTelemetry(), []);
  // 设置（P2-C11 世界接线）：设备项存本机；账号项以服务端为准（P2-B16，经 settingsLink 接资产会话，进世界前读本地暂存）；
  // 世界层订阅设备项与账号项，改了立即生效。
  const settingsLink = useMemo(() => createSettingsLink(), []);
  const settings = useMemo(() => {
    const storage = browserSettingsStorage();
    const account = createServerAccountSettings({ view: settingsLink.view, subscribe: settingsLink.subscribe, send: settingsLink.send, pendingKeys: settingsLink.pendingKeys, local: createLocalAccountSettingsStore(storage), storage });
    return { device: createDeviceSettingsStore(storage), account, keymap: createKeymapStore(storage) };
  }, [settingsLink]);
  useEffect(() => () => settings.account.dispose(), [settings]);
  // HUD 布局（UI-SET-002 后一半）：只存本机；编辑中 HUD 显示预览。
  const hudLayout = useMemo(() => createHudLayoutStore(browserSettingsStorage()), []);
  const hudLayoutState = useSyncExternalStore(hudLayout.subscribe, hudLayout.get);
  const windows = useGameWindows(hud !== null, undefined, settings.keymap.get);
  // HUD 上的键位文字跟着改键走（UI-SET-002）。
  const bindings = useSyncExternalStore(settings.keymap.subscribe, settings.keymap.get);
  // 教学高亮只框有内容的 HUD 元素（总指挥 2026-12-26）：每次重画时按 HUD 当前的目标与拾取列表判断。
  const tutorialEmptyHud = useCallback(
    (element: Parameters<ReturnType<typeof emptyHudOf>>[0]) =>
      emptyHudOf({ hasTarget: hud?.read().target != null, loot: hud?.loot?.read() ?? null, nowMs: hud?.loot?.now?.() ?? Date.now() })(element),
    [hud],
  );
  // 任务交互按钮（P2-S07f）：身边 2 m 内在等交互的点（服务端按 2.5 m 判，留余量）。
  const interactBake = hud?.bake ?? null;
  const interactSource = useMemo<InteractSource | null>(() => {
    if (interactBake === null) return null;
    return {
      near: () => {
        const self = feedRef.current?.store.get().self ?? null;
        const pos = sessionRef.current?.position() ?? null;
        if (self === null || pos === null) return null;
        return nearestInteract(interactBake.markers, pendingInteractIds(self.quests), pos, INTERACT_NEAR_M);
      },
    };
  }, [interactBake]);
  const hudKeys = useMemo(() => hudKeysOf(bindings), [bindings]);
  const tutorialView = useWorldTutorial(hud?.tutorial ?? null);
  const noSubscribe = useCallback(() => (): void => undefined, []);
  const quests = useSyncExternalStore(assets?.subscribeIdentity ?? noSubscribe, assets?.questLive ?? (() => NO_QUESTS));
  // 任务追踪导航：寻路中、已停止的状态并进追踪视图；点条目走向目标。
  const questNav = hud?.questNav ?? null;
  const navState = useSyncExternalStore(questNav?.subscribe ?? noSubscribe, questNav?.get ?? (() => NO_NAV));
  const questTracker = useMemo(() => {
    const tracker = quests.tracker.phase === "ready" ? { ...quests.tracker, navigatingId: navState.navigatingId, navigationFailed: navState.failed, navigationCompleted: navState.completed === true } : quests.tracker;
    return { tracker, onNavigate: questNav === null ? NO_NAVIGATE : (id: string) => questNav.navigate(id) };
  }, [quests, navState, questNav]);
  const feedRef = useRef<WorldFeed | null>(null);
  const npcChangeRef = useRef<(phase: NpcPhase) => void>(() => undefined);
  // 自己的预测位置（毫米）：NPC 窗口按它判断是否走出服务距离（ISS-373）。
  const selfPositionMm = useCallback((): PositionMm | null => {
    const p = sessionRef.current?.position();
    return p === undefined ? null : { xMm: Math.round(p.x * 1000), yMm: Math.round(p.y * 1000) };
  }, []);
  const npcFlow = useNpcFlow(windows, () => sessionRef.current?.npc ?? null, hud !== null ? (feedRef.current?.store ?? null) : null, selfPositionMm);
  npcChangeRef.current = npcFlow.onChange;
  // 对话中的 NPC 转向玩家，关掉对话后转回地图朝向（总指挥 2026-12-31）。
  const talkingNpc = talkingNpcOf(npcFlow.phase, windows.open, npcFlow.windows.context);
  useEffect(() => sessionRef.current?.setTalkingNpc(talkingNpc), [talkingNpc]);
  const [menuOpen, setMenuOpen] = useState(false);
  // Esc 的顺序（总指挥 2026-12-02）：先取消目标（世界层处理），再关最上层窗口，都没有才开关系统菜单。
  const escapeRef = useRef<() => void>(() => undefined);
  const cameraAttrs = useCameraAttrs();
  const readSelf = useCallback(() => sessionRef.current?.position() ?? { x: 0, y: 0 }, []);
  // 已发现的地图（服务端每次快照下发，f84e2ace）：世界地图打开时取。
  const readDiscovered = useCallback((): readonly string[] => feedRef.current?.store.get().discoveredMapIds ?? [], []);
  const readBosses = useCallback((): readonly RegionBossRow[] => regionBossRowsOf(feedRef.current?.store.get().regionBossWindows), []);
  // 服务端地图视图（P2-S07h）与视野里的界碑：地图窗口按刷新间隔取；视图没到为 null，窗口按烘焙数据画。
  // 任务标记的名字取已接任务的目标文案（questLive.objectiveKeys）。
  const objectiveKeys = quests.objectiveKeys;
  const readMapView = useCallback((): ServerMapSource | null => {
    const st = feedRef.current?.store.get();
    return st?.mapView == null ? null : { view: st.mapView, seen: seenWaystonesOf(st.entities), objectiveKeys };
  }, [objectiveKeys]);
  useEffect(() => {
    // 世界页的事件并入账号会话建立的上报通道；直接打开世界页而没有账号会话时只留在本地缓冲。
    let off = (): void => undefined;
    let live = true;
    void import("../telemetry/boot").then((m) => {
      const sender = m.activeUploader();
      if (live && sender !== null) off = m.forwardEvents(telemetry, sender);
    }, () => undefined);
    return () => {
      live = false;
      off();
    };
  }, [telemetry]);
  useEffect(() => {
    // 头顶名字的文案表与 HUD 同一包，懒加载后接入；接入前先显示模板 ID。
    let live = true;
    void import("../app/panels/hud/name-copy").then((m) => {
      if (live) setNameCopy(m.hudNameCopy);
    }, () => undefined);
    return () => {
      live = false;
      setNameCopy(null);
    };
  }, []);
  const subscribeHud = useCallback((refresh: () => void): (() => void) => {
    refreshers.current.add(refresh);
    return () => refreshers.current.delete(refresh);
  }, []);
  // 会话已失效（被顶号、登录失效）时 HUD 显示“返回登录”对话框：系统菜单不显示、Esc 也不再打开它（menu-visibility.ts）。
  const sessionLost = useSyncExternalStore(subscribeHud, () => hud !== null && hud.read().link.lost !== null);
  escapeRef.current = () => {
    if (sessionLost) return;
    if (npcFlow.panelShown) {
      npcFlow.close();
      return;
    }
    if (!windows.closeTop()) setMenuOpen((open) => !open);
  };
  useEffect(() => {
    if (!__SHJ_DEV_PAGES__) return undefined;
    const onKey = (e: KeyboardEvent): void => {
      if (isDebugHotkey(e)) setDebugOn((on) => !on);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
  const sessionRef = useRef<WorldSession | null>(null);
  const respawnRef = useRef<RespawnController | null>(null);
  // 交接只能取一次；StrictMode 的“卸载再挂载”要能拿到同一份，所以放在 ref 里，真正的拆除延后到确认不再挂载。
  const handoffRef = useRef<WorldHandoff | null | undefined>(undefined);
  const teardownRef = useRef(0);

  useEffect(() => {
    const host = hostRef.current;
    const base = baseRef.current;
    const knob = knobRef.current;
    if (!host || !base || !knob) return undefined;
    window.clearTimeout(teardownRef.current);
    if (handoffRef.current === undefined) handoffRef.current = takeHandoff();
    const source = resolveFeedSource(handoffRef.current, loadMock !== null, window.location.hash);
    if (source.kind === "none") {
      // 没有进入世界的交接（多半是世界页整页刷新）：回首页；登录会话还有效就落在选角、选中刚才的角色，失效落在登录。
      setNoSession(true);
      window.location.replace("#/");
      return undefined;
    }
    let session: WorldSession | null = null;
    let feed: WorldFeed | null = null;
    let cancelled = false;
    let stopReenter: (() => void) | null = null;
    let offMapSwitch: (() => void) | null = null;
    let offDisplay: (() => void) | null = null;
    let offMarks: (() => void) | null = null;
    let offPushedErrors: (() => void) | null = null;
    let offTalismanStash: (() => void) | null = null;
    let chat: ChatFeed | null = null;
    let worldAssets: WorldAssets | null = null;
    let worldHotbar: WorldHotbar | null = null;
    let offAssetProbe: (() => void) | null = null;
    let worldLoot: WorldLoot | null = null;
    let tutorialCmds: TutorialCommands | null = null;
    let interactCmds: InteractCommands | null = null;
    const joystickSizes = { baseDiameterPx: base.offsetWidth, knobDiameterPx: knob.offsetWidth };
    const hooks = {
      onNotice: showNotice,
      onRecallError: (code: number) => showNoticeText(lookupCopy(describeError(code).copyKey)),
      onChannelNotice: showNoticeText,
      onJoystick: setStick,
      onCombatChange: () => refreshers.current.forEach((refresh) => refresh()),
      onEscape: () => escapeRef.current(),
      onNpcChange: (phase: NpcPhase) => npcChangeRef.current(phase),
      onSelfHit: () => hitRef.current(),
    };
    const mapId = source.kind === "net" ? source.handoff.feed.store.get().mapId || MAP_ID : mockMapIdFrom(window.location.hash, MAP_ID);
    loadBake(mapId)
      .then(async (loaded) => {
        const bake = __SHJ_DEV_PAGES__ && source.kind !== "net" ? withDevSpawn(loaded, window.location.hash) : loaded;
        // 当前地图的烘焙（换图后更新）；死亡画面取复活点名称用。
        let currentBake = bake;
        if (source.kind === "net") feed = source.handoff.feed;
        else if (loadMock !== null) feed = await loadMock(bake, units);
        else throw new Error("no feed source");
        feedRef.current = feed;
        const active = feed;
        setSimulated(feed.simulated);
        const netNow = source.kind === "net" ? source.handoff.net : null;
        const groundLoot = groundLootReader(() => active.store.get(), itemName);
        const dropTracker = createPersonalDropTracker();
        // 背包或暂存里有这个模板的实例（服务端资产快照）：教学“已拾取”的正向条件。
        const ownsTemplate = (templateId: string): boolean => [...(worldAssets?.session.get()?.assets.items.values() ?? [])].some((i) => i.templateId === templateId);
        const sessionDeps = (b: BakedMap): SessionDeps => ({
          keymap: settings.keymap,
          bake: b,
          feed: active,
          palette: readDocumentPalette(),
          damagePalette: readDocumentDamagePalette(),
          joystickSizes,
          hooks,
          telemetry,
          // 单向延迟取往返的一半；没有测到就按 0，预警显示时间不扣减。
          latencyMs: () => (netNow?.getState().rttMs ?? 0) / 2,
          // 地面掉落（P2-C13）：到期时刻是服务端时刻，“现在”取同一时基的服务端时钟估计。
          loot: {
            read: groundLoot,
            now: () => active.store.serverUnixMs(performance.now()),
            copy: lootWorldCopy,
            palette: readDocumentLootPalette(),
            urgentWarnMs: lootConfig.urgentWarnMs,
            click: (dropId) => worldLoot?.click(dropId) ?? false,
          },
        });
        // 游戏内错误码、技能说明等后加载文案要在会话开始前就绪（世界分包预算，总指挥 2026-12-25）。
        await lateCopyReady();
        if (cancelled) return;
        const first = await createWorldSession(host, sessionDeps(bake));
        if (cancelled) return first.destroy();
        // 当前画着的会话：换图（watchMapSwitch）时整个换掉，下面的读取都经它，不留旧会话。
        let s = first;
        const adopt = (next: WorldSession): void => {
          s = next;
          session = next;
          sessionRef.current = next;
          const offShow = bindWorldDisplay(settings.device, displayTarget(next.display));
          const offControls = bindWorldControls(settings.account, next.controls);
          offDisplay = () => {
            offShow();
            offControls();
          };
        };
        adopt(first);
        // 过城门、传送换图：一换图先停掉旧会话的一切移动输出（halt），再按新图的烘焙重建世界画面与小地图
        // （town01 2026-12-17，原先一直画着进世界时那张图；旧会话在新图加载期间还按旧图坐标重发点地路径）。
        // 比对用服务端的地图 ID（试验场实例带 #rN 后缀，烘焙里是原图 ID），不然进试验场会多重建一次。
        offMapSwitch = watchMapSwitch(active.store, mapId, async (mapId) => {
          // P2-A19：交互组的中间步骤只在服务端那张图的循环里，换图后整组按未完成显示。
          interactCmds?.clearGroups();
          const nextBake = await loadBake(mapId);
          currentBake = nextBake;
          const next = await createWorldSession(host, sessionDeps(nextBake));
          if (cancelled) return next.destroy();
          offDisplay?.();
          s.destroy();
          adopt(next);
          setHud((h) => (h === null ? h : { ...h, map: mapShapeOf(nextBake, __SHJ_DEV_PAGES__), bake: nextBake, marks: minimapMarksFor(active.store.get(), nextBake) }));
          return undefined;
        }, () => s.halt(), (mapId) => {
          // 新图加载失败（P2-C14）：回到角色选择，选角页凭恢复记录选中该角色并给“重试进入”。
          if (cancelled || source.kind !== "net") return;
          writeWorldRecover(browserWorldRecoverStorage(), { characterId: source.handoff.characterId, mapId });
          window.location.replace("#/");
        });
        const net = source.kind === "net" ? source.handoff.net : null;
        if (net !== null) {
          const respawn = createRespawnController(net, (code) => lookupCopy(describeError(code).copyKey), hooks.onCombatChange);
          respawnRef.current = respawn;
          worldAssets = createWorldAssets(net, CLIENT_BUILD, () => active.store.get().self, () => active.store.serverUnixMs(performance.now()), (l) => active.store.subscribe(l), source.kind === "net" ? source.handoff.characterId : "");
          setAssets(worldAssets);
          settingsLink.attach(linkSessionOf(worldAssets.session));
          // 快捷栏布局按角色存服务端（P2-B16）；视图到达前读本地存的布局，老号第一次进世界时把本地布局迁移上去。
          worldHotbar = createWorldHotbar(worldAssets.session, source.kind === "net" ? source.handoff.characterId : "");
          setHotbarStore(worldHotbar.store);
          setChatSizeStore(createChatSizeStore(browserHotbarStorage(), source.kind === "net" ? source.handoff.characterId : ""));
          const wa = worldAssets;
          tutorialCmds = createTutorialCommands({ sendIntent: (p) => net.sendIntent(p), subscribeDownlink: (l) => active.subscribeDownlink(l), subscribeIssues: (l) => net.subscribeIssues(l) });
          setTutorial(tutorialCmds);
          interactCmds = createInteractCommands({ sendIntent: (p) => net.sendIntent(p), subscribeDownlink: (l) => active.subscribeDownlink(l), subscribeIssues: (l) => net.subscribeIssues(l) });
          setInteract(interactCmds);
          worldLoot = createWorldLoot({
            sendIntent: (p, requestId) => net.sendIntent(p, requestId),
            subscribeDownlink: (l) => active.subscribeDownlink(l),
            subscribeIssues: (l) => net.subscribeIssues(l),
            read: groundLoot,
            pickupRangeMm: () => active.store.get().pickupRangeMm,
            self: () => (active.store.get().self === null ? null : s.position()),
            now: () => active.store.serverUnixMs(performance.now()),
            assets: wa.session,
            settings: () => settings.account.get(),
          });
          if (__SHJ_DEV_PAGES__) {
            void import("./asset-probe").then((m) => {
              if (!cancelled) offAssetProbe = m.attachAssetProbe(net, wa.session, CLIENT_BUILD);
            }, () => undefined);
          }
          stopReenter = watchReenter({
            net,
            mapContentHash: () => active.store.get().mapContentHash,
            onRejected: (code) => setReenterFailure(lookupCopy(describeError(code).copyKey)),
          });
        }
        const readExt = () => {
          const localNowMs = performance.now();
          return {
            link: net === null ? IDLE_LINK : readNet(net.getState(), netConfig.weakRttMs).link,
            respawn: respawnRef.current?.ui() ?? { pending: false, failure: null },
            serverUnixMs: active.store.serverUnixMs(localNowMs),
            localNowMs,
            skills: s.skillUi(),
            respawnPoints: currentBake.respawnPoints,
            danger: s.danger(),
            control: s.control(),
          };
        };
        const readLevel = (): HudView["net"] => (net === null ? "ok" : readNet(net.getState(), netConfig.weakRttMs).level);
        chat = createChatFeed({ subscribeDownlink: (l) => active.subscribeDownlink(l), readState: () => active.store.get(), max: hudConfig.chatMaxMessages, fullIntervalMs: hudConfig.chatCultivationFullIntervalMs, now: () => performance.now() });
        // 小地图地点随服务端地图视图与视野里的界碑刷新（P2-C10 接 S07h）。
        // 服务端主动推送的错误（出口被挡、交接打断、过图与回城失败或超时复原 ISS-395）出提示。
        offPushedErrors = watchPushedErrors((l) => active.subscribeDownlink(l), (key) => showNoticeText(lookupCopy(key)), { repeatMs: hudConfig.pushedErrorRepeatMs, now: () => performance.now() });
        offTalismanStash = watchTalismanStash((l) => active.subscribeDownlink(l), (key) => showNoticeText(lookupCopy(key)));
        offMarks = watchMinimapMarks(active.store, () => currentBake, (marks) => setHud((h) => (h === null ? h : { ...h, marks })));
        setHud({
          chat,
          map: mapShapeOf(bake, __SHJ_DEV_PAGES__),
          bake,
          marks: minimapMarksFor(active.store.get(), bake),
          read: () => readHudView(active.store.get(), s.selected(), s.position(), readLevel(), readExt()),
          respawn: () => respawnRef.current?.request(),
          retryNet: () => net?.retry(),
          loot: worldLoot?.source ?? null,
          questNav: s.questNav,
          tutorial: { read: () => active.store.get().self?.tutorial ?? null, subscribe: (l) => {
              const offWorld = active.store.subscribe(l);
              const offAssets = worldAssets?.session.subscribe(l);
              return () => {
                offWorld();
                offAssets?.();
              };
            },
            personalDrop: () => dropTracker.observe(personalDropOf(groundLoot()), ownsTemplate),
            project: (pos) => projectMarker(s.screenAt(pos.x, pos.y, 0), { width: window.innerWidth, height: window.innerHeight }, TUTORIAL_LAYER_UNIT_PX) },
        });
        // 开发构建的模拟源：开场选中最近的一只怪做目标（方案 C 对照截图用；正式连接不走这里）。
        if (__SHJ_DEV_PAGES__ && active.simulated) s.cycleTarget();
        if (__SHJ_DEV_PAGES__) {
          setProbe(() => () => {
            const p = s.position();
            return { fps: Math.round(s.scene.app.ticker.FPS), units: s.unitCount(), x: p.x, y: p.y };
          });
        }
        return undefined;
      })
      .catch((err: unknown) => {
        console.error("[world] scene failed", err);
        if (!cancelled) setFailed(true);
      });
    return () => {
      cancelled = true;
      offMapSwitch?.();
      offMarks?.();
      offPushedErrors?.();
      offTalismanStash?.();
      stopReenter?.();
      offDisplay?.();
      chat?.dispose();
      offAssetProbe?.();
      worldLoot?.dispose();
      tutorialCmds?.dispose();
      interactCmds?.dispose();
      setInteract(null);
      settingsLink.detach();
      worldAssets?.dispose();
      setAssets(null);
      worldHotbar?.dispose();
      setHotbarStore(null);
      respawnRef.current?.dispose();
      respawnRef.current = null;
      session?.destroy();
      sessionRef.current = null;
      setHud(null);
      feedRef.current = null;
      if (source.kind === "mock") {
        feed?.dispose();
      } else {
        const { net, feed: netFeed } = source.handoff;
        teardownRef.current = window.setTimeout(() => {
          netFeed.dispose();
          net.disconnect();
          handoffRef.current = null;
        }, 0);
      }
    };
    // showNotice 只在挂载时取一次即可：它内部只调用 setState。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <HudKeysContext.Provider value={hudKeys}>
    <main className="world" {...cameraAttrs}>
      <div ref={hostRef} className="world__canvas" data-testid="world-canvas" />
      <HitVignette bind={bindHit} />
      <div
        ref={baseRef}
        className="world__stick"
        data-active={stick?.active ?? false}
        style={cssNumbers({
          "--stick-x": stick?.originX ?? 0,
          "--stick-y": stick?.originY ?? 0,
          "--knob-x": stick?.knobX ?? 0,
          "--knob-y": stick?.knobY ?? 0,
        })}
        aria-hidden="true"
      >
        <div ref={knobRef} className="world__knob" />
      </div>
      {DebugPanel !== null && debugOn ? (
        <Suspense fallback={null}>
          <DebugPanel
            probe={probe}
            simulated={simulated}
            units={units}
            unitsMax={UNITS_MAX}
            unitsStep={UNITS_STEP}
            onUnits={(n) => {
              setUnits(n);
              feedRef.current?.setMonsterCount?.(n);
            }}
            zones={zones}
            onZones={(visible) => {
              setZones(visible);
              sessionRef.current?.setZonesVisible(visible);
            }}
          />
        </Suspense>
      ) : null}
      {hud ? (
        <Suspense fallback={null}>
          <HudLayoutProvider edits={hudLayoutState.shown}>
          <Hud
            read={hud.read}
            subscribe={subscribeHud}
            map={hud.map}
            mapMarks={hud.marks}
            renderIcon={renderHudIcon}
            onCycleTarget={() => sessionRef.current?.cycleTarget()}
            onCast={(cast) => sessionRef.current?.castSkill(cast)}
            onAimPreview={(preview) => sessionRef.current?.previewAim(preview)}
            onRespawn={hud.respawn}
            onRetryNet={hud.retryNet}
            onBackToLogin={() => {
              window.location.hash = BACK_TO_LOGIN_HASH;
            }}
            onRecall={() => sessionRef.current?.toggleRecall()}
            onOpenMap={() => windows.toggle("map")}
            systemHandlers={worldSystemHandlers(assets === null ? NO_ASSET_WINDOWS : windows.flags, windows.toggle)}
            chat={hud.chat}
            {...(chatSizeStore === null ? {} : { chatSize: chatSizeStore })}
            {...(hotbar === undefined ? {} : { hotbar })}
            loot={hud.loot}
            {...(tutorialView.visible === undefined ? {} : { visibleElements: tutorialView.visible })}
            questTracker={questTracker}
            telemetry={telemetry}
            now={() => performance.now()}
          />
          </HudLayoutProvider>
          {hudLayoutState.editing ? <HudLayoutEditing store={hudLayout} /> : null}
        </Suspense>
      ) : null}
      {hud && assets !== null && tutorial !== null ? (
        <Suspense fallback={null}>
          <WorldTutorial view={tutorialView.view} project={hud.tutorial.project} session={assets.session} commands={tutorial} telemetry={telemetry} onNotice={showNoticeText} emptyHud={tutorialEmptyHud} windowsOpen={windows.open.size} />
        </Suspense>
      ) : null}
      {hud && interact !== null && interactSource !== null ? (
        <Suspense fallback={null}>
          <WorldInteract source={interactSource} commands={interact} keys={bindings.interact} onNotice={showNoticeText} />
        </Suspense>
      ) : null}
      {hud && windows.open.size > 0 ? (
        <Suspense fallback={null}>
          <GameWindows state={windows} bake={hud.bake} shape={hud.map} readSelf={readSelf} readDiscovered={readDiscovered} readBosses={readBosses} readMapView={readMapView} device={settings.device} account={settings.account} keymap={settings.keymap} tutorial={tutorial} assets={assets} npc={npcFlow.windows} telemetry={telemetry} onEditHudLayout={hudLayout.startEdit} />
        </Suspense>
      ) : null}
      {hud && npcFlow.panelShown ? (
        <div data-viewport="hud-pc">
          <Suspense fallback={null}>
            <ConnectedNpcMenu
              phase={npcFlow.phase}
              npcId={npcFlow.npcId}
              supports={npcFlow.supports}
              onChoose={npcFlow.choose}
              onRetry={npcFlow.retry}
              onClose={npcFlow.close}
              initial={npcMenuAt(npcFlow.phase, sessionRef.current)}
              assets={assets?.session ?? null}
              selfNode={feedRef.current?.store.get().self?.realmNode ?? null}
              telemetry={telemetry}
            />
          </Suspense>
        </div>
      ) : null}
      {hud && systemMenuShown({ open: menuOpen, sessionLost }) ? (
        <Suspense fallback={null}>
          <SystemMenu
            inCombat={feedRef.current?.store.get().self?.inCombat ?? false}
            onBackToRoster={() => {
              window.location.hash = "#/";
            }}
            onSwitchAccount={() => {
              window.location.hash = LOGOUT_HASH;
            }}
            onSettings={() => {
              setMenuOpen(false);
              windows.show("settings");
            }}
            onExit={() => {
              window.location.hash = LOGOUT_HASH;
            }}
            onClose={() => setMenuOpen(false)}
          />
        </Suspense>
      ) : null}
      {notice ? (
        <div className="world__notice">
          <Toast kind={notice.kind} text={notice.text} />
        </div>
      ) : null}
      {reenterFailure !== null ? (
        <div className="world__notice">
          <Toast kind="warn" text={reenterFailure} />
        </div>
      ) : null}
      {failed ? <p className="world__error">{t("loc.ui.world.failed")}</p> : null}
      {noSession ? (
        <p className="world__error" data-testid="world-no-session">
          {t("loc.ui.world.no_session")}
        </p>
      ) : null}
    </main>
    </HudKeysContext.Provider>
  );
}
