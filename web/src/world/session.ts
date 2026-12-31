// 世界会话的装配：烘焙地图 + 世界数据源（状态层）→ 预测、输入、场景显示、镜头跟随。
// 逻辑部分在 assemble.ts（不含 PixiJS，有单元测试）；这里只把它接到 PixiJS 场景与浏览器事件上。
import { materialAtMetres } from "./predict/bake-ground";
import { attachDebugProbe } from "./debug-attach";
import { lookupCopy } from "../i18n";
import type { ControlResistReason } from "../gen/shj/v1/world_combat_pb";
import { createWorldController, type ControllerNotice } from "./assemble";
import { createZoomController, sceneZoomAt } from "./camera-zoom";
import { bindWheelZoom } from "./input/bind-wheel-zoom";
import { browserStorage } from "../app/device-prefs";
import { combinedZoom, readUserZoomLevel, stepZoomLevel, userZoomFactor, writeUserZoomLevel } from "./user-zoom";
import protoConfig from "./data/proto-config.json";
import type { WorldFeed } from "./feed";
import { pickCycleTarget } from "./hud-source";
import { classSkillIdAt, type SkillUi } from "./hud-skills";
import type { AimPreview, SkillCast } from "../app/panels/hud/skill-types";
import { hudCastAim, keyboardAim, previewGeometry, toWorldAim } from "./input/skill-aim";
import { castWithApproach } from "./input/approach-cast";
import { attackerToSelect } from "./input/auto-target";
import { isSelfHpHit } from "./fx/self-hit";
import { createAimPreviewLayer } from "./scene/aim-preview";
import { createClickMark } from "./scene/click-mark";
import { skillDisplayOf } from "./skill-display";
import { bindDom } from "./input/bind-dom";
import { createRecallControl } from "./recall-control";
import combatConfig from "./input/combat-config.json";
import type { CombatInputState } from "./input/combat-input";
import { createJoystick, type JoystickSizes, type JoystickState } from "./input/joystick";
import { pickEntity } from "./input/pick";
import { buildNavGrid } from "./movement/navgrid";
import { whiteboxFromBake, type BakedMap, type CorrectionRecord } from "./predict";
import { screenToWorld, worldToScreen } from "./projection";
import renderConfig from "./render-config.json";
import { isResourceId, rid } from "../assets/manifest";
import { getImageLoader, sharedManifest } from "../assets/runtime";
import type { FitLookup } from "./scene/landmark-art";
import { Container, Texture } from "pixi.js";
import { setCameraPreset } from "./camera-frame";
import { dimmedAsAlly, type WorldDisplayTarget } from "./display-settings";
import { allyOfEntity } from "./skill-target";
import { shouldAttackOnSelect, type WorldControlsTarget } from "./world-controls";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { atlasFor, tileMetersOf } from "./scene/atlas-layout";
import { blockerDrawn, blockerStyleOf } from "./scene/blocker-style";
import { createAtlasGroundSource, sliceAtlas } from "./scene/atlas-ground";
import { transitionKey } from "./scene/ground-transition";
import type { DamagePalette, LootPalette, Palette } from "./scene/palette";
import { createDamageLayer } from "./scene/damage-layer";
import { floatSide, floatersOf, healFloatersOf, resistFloatersOf, type DamageFact, type HealFact } from "./scene/damage-floaters";
import { createTelegraphLayer, type TelegraphDraw } from "./scene/telegraph-layer";
import { createLootLayer, type LootLabelCopy, type LootLayer, type LootPointer } from "./scene/loot-layer";
import type { GroundLoot } from "./scene/loot-labels";
import type { RenderQuality } from "./scene/telegraph-style";
import { countdownShape, telegraphGeometry } from "./scene/telegraph-geometry";
import { zoneEdgeOf } from "./scene/telegraph-edge";
import { createTelegraphTracker, type CastSource } from "./scene/telegraph-tracker";
import { groundWarningViews } from "./scene/ground-warnings";
import { createGroundAreaLayer } from "./scene/ground-area-layer";
import { groundAreaDraws } from "./scene/ground-area-draws";
import { readDocumentAreaPalette } from "./scene/ground-area-style";
import { groundAreaViewsOf } from "./ground-areas";
import { telegraphVisibleEvent } from "./telegraph-report";
import { controlOf, createControlLinger, type ControlNow } from "./control-state";
import hudConfig from "../app/panels/hud/hud-config.json";
import { createDangerLinger, dangerPromptOf, drawsGroundTelegraph, promptWorthy, type DangerPrompt, type DangerSource } from "./danger-prompt";
import { MonsterRank } from "../gen/shj/v1/world_pb";
import type { UiTelemetry } from "../telemetry/ui-events";
import { createCueBuilder } from "./fx/cues";
import { createWorldFxPlayer } from "./fx/world-fx";
import { createPixiFxStage } from "./scene/fx-stage";
import { createFeelDriver } from "./scene/feel-driver";
import { uiScaleFor } from "./scene/overhead-layout";
import { createWorldEntities } from "./scene/world-entities";
import { createWorldScene } from "./scene/world-scene";
import { getSpriteLoader } from "./sprites/sprite-loader";
import { createNavResume, navResumeFacts } from "./nav-resume";
import { channelCompleteNotice, channelInterruptNotice } from "./channel-notice";
import { createQuestNav, type QuestNav } from "./quest-nav";
import { createNpcSession } from "./npc/npc-session";
import npcConfig from "./npc/npc-config.json";
import type { NpcInteraction, NpcPhase } from "./npc/npc-interaction";
import { createPerfSampler, gpuLabel, type PerfDisplay } from "../telemetry/perf";
import telemetryConfig from "../telemetry/telemetry-config.json";
import { DEFAULT_BINDINGS, SKILL_ACTIONS, type KeyBindings } from "../app/keymap/keymap";
import { motionAllowed, readMotionSetting } from "../app/account/ambience-motion";
import { createInteractRingLayer } from "./scene/interact-ring";
import { INTERACT_NEAR_M, interactPointsOf, nearestPointId } from "./interact/interact-model";

const BYTES_PER_MB = 1024 * 1024;

/** 浏览器给得出已用堆内存时返回兆字节（非标准接口，没有就是 null）。 */
function heapMb(): number | null {
  const mem = (performance as Performance & { readonly memory?: { readonly usedJSHeapSize: number } }).memory;
  return mem === undefined ? null : Math.round(mem.usedJSHeapSize / BYTES_PER_MB);
}

const MM_PER_M = 1000;

/** 还没有队伍与敌我关系数据：敌我未知（null），别的玩家的非关键表现按队友特效调淡（总指挥 2026-12-26 裁定，按 P2-C12 原文默认降低）。 */


/** 动效开关（设置里的“减少动态效果”与系统减弱动效）：每秒重读一次，设置改了不用重进地图。 */
const MOTION_RECHECK_MS = 1000;
function createMotionReader(): (nowMs: number) => boolean {
  let at = Number.NEGATIVE_INFINITY;
  let on = true;
  return (nowMs) => {
    if (nowMs - at < MOTION_RECHECK_MS) return on;
    at = nowMs;
    const reduced = typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    let storage: Pick<Storage, "getItem"> | null = null;
    try {
      storage = window.localStorage;
    } catch {
      storage = null;
    }
    on = motionAllowed({ reducedMotion: reduced, setting: readMotionSetting(storage) });
    return on;
  };
}

export type SessionNotice = ControllerNotice | "map-mismatch";

export interface SessionHooks {
  readonly onNotice: (notice: SessionNotice) => void;
  readonly onJoystick: (state: JoystickState) => void;
  /** 选中、追击状态变化（HUD 借此立刻刷新目标框）。 */
  readonly onCombatChange: (state: CombatInputState) => void;
  /** Esc 没有目标可取消时（总指挥 2026-12-02：由世界页关窗口或开系统菜单）。 */
  readonly onEscape?: () => void;
  /** NPC 交互状态变化（P2-C14：打开服务菜单、走过去、显示错误）。 */
  readonly onNpcChange?: (phase: NpcPhase) => void;
  /** 服务端以错误码拒绝了回城（P2-C10：城内按 H 的 1054 等），由世界页按错误码文案提示。 */
  readonly onRecallError?: (code: number) => void;
  /** 自己的物品读条或持续观察被服务端打断（总指挥 2026-12-29），世界页在屏幕中间提示。 */
  /** 读条提示；kind 不给按“注意”样式（被打断），读完落地给 success。 */
  readonly onChannelNotice?: (text: string, kind?: "success") => void;
  /** 自己受到生命伤害（手感裁定⑤：世界页在屏幕边缘闪一下轻红晕）。 */
  readonly onSelfHit?: () => void;
}

export interface SessionDeps {
  /** 当前键位（改键 UI-SET-002，本机存）；不给用配置的缺省键位。每次按键都取一次，改了立即生效。 */
  readonly keymap?: { readonly get: () => KeyBindings };
  readonly bake: BakedMap;
  readonly feed: WorldFeed;
  readonly palette: Palette;
  /** 伤害数字五种样式的颜色（tokens 的 --dmg-*）。 */
  readonly damagePalette: DamagePalette;
  readonly joystickSizes: JoystickSizes;
  readonly hooks: SessionHooks;
  /** combat.telegraph.visible 等战斗表现埋点的出口。 */
  readonly telemetry: UiTelemetry;
  /** 单向网络延迟估计（毫秒），预警显示时长据此扣减；未知返回 0。 */
  readonly latencyMs: () => number;
  /** 画质档（P2-C11 设置的“画质”，只影响预警的动态效果，预警任何画质都显示）；不给为高画质。设置接线前只有技能表现试验页用它截图比对。 */
  readonly renderQuality?: RenderQuality;
  /** 地面掉落（P2-C13）：给了才画光柱与标签。真实掉落快照的接线在合同之后；现在只有技能表现试验页用示例数据。 */
  readonly loot?: SessionLoot;
}

export interface SessionLoot {
  /** 当前地面掉落（世界坐标米，到期时刻是服务端给的绝对时刻）。 */
  read(): readonly GroundLoot[];
  /** 与服务端到期时刻同一时基的“现在”（毫秒）。 */
  now(): number;
  readonly copy: LootLabelCopy;
  readonly palette: LootPalette;
  readonly urgentWarnMs: number;
  /** 左键点到地上的掉落：返回 true 表示已处理（发了拾取），这一下不再当作点地移动。 */
  readonly click?: (dropId: string) => boolean;
}

function createSessionLoot(scene: Awaited<ReturnType<typeof createWorldScene>>, loot: SessionLoot | undefined, strokeColor: number): LootLayer | null {
  if (loot === undefined) return null;
  return createLootLayer({ beams: scene.layers.objects, labels: scene.layers.fx, palette: loot.palette, copy: loot.copy, strokeColor, urgentWarnMs: loot.urgentWarnMs, inLimit: () => scene.limit() });
}

export interface WorldSession {
  readonly scene: Awaited<ReturnType<typeof createWorldScene>>;
  /** 自己的预测位置（米）。 */
  /** 本地预测的位置（米）与朝向（毫度）。 */
  position(): { x: number; y: number; facingMdeg?: number };
  /** 当前选中的目标实体 ID。 */
  selected(): bigint | null;
  /** 目标切换：按离自己由近到远轮换，只选中不追击。 */
  cycleTarget(): void;
  /** 技能键：普攻键走追击，其余提交施放意图。 */
  castSkill(cast: SkillCast): void;
  /** 指向期间在地面画预览；null 或取消区上清除。 */
  previewAim(preview: AimPreview | null): void;
  /** 技能的等待与被拒状态（HUD 技能区显示用）。 */
  skillUi(): SkillUi;
  /** 屏幕中央的关键提示（UI-HUD-005）：站在敌方预警里或被锁定时给，没有为 null。每帧随预警一起更新。 */
  danger(): DangerPrompt | null;
  /** 带最短显示时长的失控提示（control-state createControlLinger）。 */
  control(): ControlNow | null;
  /** HUD 回城按钮（P2-C10）：没在读条时开始回城，读条中取消。 */
  toggleRecall(): void;
  /** 当前显示的实体个数（含自己）。 */
  unitCount(): number;
  /** 鼠标悬停的实体（输入层按鼠标移动点选后调用，P1 v0.1）；null 清除。选中标记强于悬停标记。 */
  setHovered(id: bigint | null): void;
  /** 正在对话的 NPC：它转向玩家（总指挥 2026-12-31）；null 清除。 */
  setTalkingNpc(id: bigint | null): void;
  setZonesVisible(visible: boolean): void;
  /** 点 NPC 打开服务菜单的交互（P2-C14）。 */
  readonly npc: NpcInteraction;
  /** 任务追踪导航：点追踪条目走向目标（P2-C 任务追踪）。 */
  readonly questNav: QuestNav;
  /** 实体此刻在窗口上的位置（像素，取离地 heightM 米处）；不在可见范围为 null。 */
  screenOf(entityId: bigint, heightM: number): { x: number; y: number } | null;
  /** 世界坐标（米，离地 heightM 米）此刻在窗口上的位置（像素）；教学的世界标记用。 */
  screenAt(x: number, y: number, heightM: number): { x: number; y: number };
  /** 设置里的设备项（P2-C11 世界接线）：由设置订阅推过来，即时生效。 */
  readonly display: WorldDisplayTarget;
  /** 设置里的操作项（左键点地移动、选中后自动普攻），由世界页按账号项存储推过来。 */
  readonly controls: WorldControlsTarget;
  corrections(): readonly CorrectionRecord[];
  /** 换图时马上停掉移动与意图输出（新图会话建好之前旧会话还在跑帧），画面照旧直到 destroy。 */
  halt(): void;
  destroy(): void;
}

/** 阻挡侧面的崖面（render-config blockers.cliff.ids）：按资源 ID 懒加载，缺图、占位或失败的跳过；一张都没有时阻挡退回两色侧面。 */
async function loadCliffs(): Promise<Texture[]> {
  const loaded = await Promise.all(renderConfig.blockers.cliff.ids.map((id) => getImageLoader().get(rid(id))));
  return loaded.flatMap((r) => (r.status === "ready" && !r.placeholder ? [Texture.from(r.value)] : []));
}

/** 资源清单里各地标图的摆放规格（后端 23aa4de8）；没有的退回 render-config。 */
const manifestFits = (): Promise<FitLookup> => sharedManifest().then((m) => (id: string) => (isResourceId(id) ? m.entries.get(id)?.fit : undefined));

export async function createWorldSession(host: HTMLElement, deps: SessionDeps): Promise<WorldSession> {
  const { bake, feed, palette, hooks } = deps;
  const spawn = bake.spawnPoints[0] ?? { id: "", xMm: bake.widthMm / 2, yMm: bake.heightMm / 2 };
  const map = whiteboxFromBake(bake, spawn);
  const scene = await createWorldScene(host, map, palette, materialAtMetres(bake.ground));
  let alive = true;
  // 纠正记录在下面建好的预测器里；调试对象只在被读取时才取，那时 controller 早已建好。
  const offProbe = __SHJ_DEV_PAGES__
    ? attachDebugProbe(feed, { screenAt: (x, y) => { const s = worldToScreen({ x, y, z: 0 }); return scene.toClient(s.sx, s.sy); }, corrections: () => controller.corrections(), sends: () => controller.sends(), predicted: () => controller.selfView(now()), overlays: () => ({ effects: (feed.store.get().self?.effects ?? []).map((e) => ({ statusId: e.statusId, category: e.category, expiresAtUnixMs: Number(e.expiresAtUnixMs) })), serverNowMs: feed.store.serverUnixMs(now()), ...entities.overlays() }) })
    : (): void => undefined;
  // 地表图集（P1-C20）：图按资源 ID 懒加载，到了且不是占位就换掉程序化地面；缺图或失败照用程序化地面。
  // 图集按地图选（render-config ground.atlasByMap，山海城用自己的铺地图集）。
  const atlas = atlasFor(bake.mapId);
  void getImageLoader()
    .get(rid(atlas.id))
    .then((r) => {
      if (!alive || r.status !== "ready" || r.placeholder) return;
      const textures = sliceAtlas(r.value, (c) => Texture.from(c), atlas);
      scene.replaceGround(createAtlasGroundSource(textures, bake.ground, renderConfig.ground.seed, atlas));
      // 阻挡画法按图集（blocker-style.ts）：野外岩台带崖面与崖顶草地，山海城坊院是坊院铺地的矮石台。
      const style = blockerStyleOf(atlas);
      const topKey = style.top.find((k) => textures[k] !== undefined);
      const top = topKey === undefined ? null : (textures[topKey] ?? null);
      const grass = textures["grass"];
      const rim = textures[transitionKey("grass", "rock")];
      const plateau = style.plateau && grass !== undefined && rim !== undefined ? { grass, rim } : null;
      const art = { top, plateau, heightM: style.heightM, topTileM: tileMetersOf(topKey ?? "", atlas), drawn: (id: string) => blockerDrawn(id, atlas) };
      if (!style.cliffs) scene.setBlockerArt({ ...art, cliffs: [] });
      else
        void loadCliffs().then((cliffs) => {
          if (alive) scene.setBlockerArt({ ...art, cliffs });
        });
    });
  const nav = buildNavGrid(map, protoConfig.pathing.cellSizeM);
  const now = (): number => performance.now();

  const controller = createWorldController({
    store: feed.store,
    bake,
    nav,
    sendIntent: (p) => feed.sendIntent(p),
    correctionThresholdMm: () => feed.correctionThresholdMm(),
    pathMaxPoints: () => feed.pathMaxPoints(),
    subscribeDownlink: (l) => feed.subscribeDownlink(l),
    now,
    notify: hooks.onNotice,
    onCombatChange: hooks.onCombatChange,
    onUnreachable: (x, y) => clickMark.show(x, y, now()),
    onWalkEnd: (reason, replans, cause) => {
      if (reason !== "interrupted") npcSession.interaction.walkEnded();
      const questId = questNav.get().navigatingId;
      questNav.walkEnded(reason, replans);
      if (cause === "combat") navResume.combatInterrupted(questId);
    },
    onPlayerMove: () => navResume.manual(),
  });
  const navResume = createNavResume(combatConfig.navResume);
  const npcSession = createNpcSession({
    feed,
    walkTo: (p) => controller.walkTo(p),
    onChange: (p) => hooks.onNpcChange?.(p),
    now,
    openTimeoutMs: npcConfig.openTimeoutMs,
    selfPosition: () => ({ xMm: Math.round(position.x * 1000), yMm: Math.round(position.y * 1000) }),
    stopShortMm: Math.round(npcConfig.stopShortM * 1000),
    settleMs: npcConfig.settleMs,
    rangeMarginMm: Math.round(npcConfig.rangeMarginM * 1000),
    arriveSlackMm: Math.round(npcConfig.arriveSlackM * 1000),
  });
  const npc = npcSession.interaction;
  const questNav = createQuestNav({
    walkTo: (p) => controller.walkTo(p),
    quests: () => feed.store.get().self?.quests ?? [],
    mapId: () => feed.store.get().mapId,
    selfPosition: () => ({ xMm: Math.round(position.x * 1000), yMm: Math.round(position.y * 1000) }),
    stopShortMm: Math.round(npcConfig.stopShortM * 1000),
    now,
    onResult: (r) => deps.telemetry.emit({ name: "navigation.route.result", ...r }),
  });
  const entities = createWorldEntities({
    map,
    store: feed.store,
    sortLayer: scene.layers.units,
    labelLayer: scene.layers.labels,
    objectLayer: scene.layers.objects,
    overlay: scene.layers.fx,
    loader: getSpriteLoader(),
    palette,
    inLimit: () => scene.limit(),
    landmarkArt: { markers: bake.markers, props: bake.props, fits: manifestFits(), loader: getImageLoader() },
  });

  const aimLayer = createAimPreviewLayer(scene.layers.objects, palette);
  const clickMark = createClickMark(scene.layers.objects, palette);
  const telegraphLayer = createTelegraphLayer(scene.layers.telegraph, palette, deps.renderQuality ?? "high");
  const areaLayer = createGroundAreaLayer(scene.layers.telegraph);
  const areaPalette = readDocumentAreaPalette();
  const damageLayer = createDamageLayer(scene.layers.damage, deps.damagePalette, palette.bg);
  const telegraphs = createTelegraphTracker();
  let danger: DangerPrompt | null = null;
  const dangerLinger = createDangerLinger();
  const controlLinger = createControlLinger(hudConfig.controlMinShowMs);
  let control: ControlNow | null = null;
  const lootLayer = createSessionLoot(scene, deps.loot, palette.bg);
  const interactRings = createInteractRingLayer(scene.layers.objects, palette.quest);
  const motion = createMotionReader();
  let damageOn = true;
  /** 当前帧率上限（设置项推来），性能采样带上。 */
  let frameCap = 0;
  const display: WorldDisplayTarget = {
    setQuality: (q) => telegraphLayer.setQuality(q),
    setDamageNumbers: (on) => {
      damageOn = on;
      scene.layers.damage.visible = on;
    },
    setAllyFxAlpha: (alpha) => {
      allyFx.alpha = alpha;
    },
    setMaxFps: (fps) => {
      frameCap = fps;
      scene.setMaxFps(fps);
    },
    setCameraPreset,
    setClarity: (clarity) => {
      scene.setClarity(clarity);
    },
    setCameraShake: (on) => feel.setShakeEnabled(on),
    setFlashScale: (scale) => {
      fxStage.setFlashScale(scale);
      allyStage.setFlashScale(scale);
    },
  };
  let clickMove = true;
  let autoAttackOnSelect = false;
  const controls: WorldControlsTarget = {
    setClickMove: (on) => {
      clickMove = on;
    },
    setAutoAttackOnSelect: (on) => {
      autoAttackOnSelect = on;
    },
  };
  /** 最近打过自己的实体与时刻（Tab 里排前面，手感裁定②）。 */
  const recentAttackers = new Map<bigint, number>();
  const attackersNow = (): ReadonlySet<bigint> => {
    const since = now() - combatConfig.cycleAttackerMemoryMs;
    for (const [id, at] of recentAttackers) if (at < since) recentAttackers.delete(id);
    return new Set(recentAttackers.keys());
  };
  /** 被怪打、自己没有目标：选中打自己的那只；开着“选中后自动普攻”时接着普攻（手感裁定①）。 */
  const selectAttacker = (sourceId: bigint, targetId: bigint): void => {
    const st = feed.store.get();
    if (st.self === null) return;
    if (targetId === st.self.entityId) recentAttackers.set(sourceId, now());
    const id = attackerToSelect({ selfId: st.self.entityId, selected: controller.combat.state().selected, sourceId, targetId, kindOf: (e) => st.entities.get(e)?.kind });
    if (id === null || !controller.combat.selectAttacker(id)) return;
    if (!shouldAttackOnSelect(autoAttackOnSelect, true)) return;
    navResume.autoEngaged();
    controller.combat.attackKey();
  };
  /** 打完自动续走：每帧看追击、目标与近处挨打的情况，到点续走同一任务。 */
  const tickNavResume = (t: number): void => {
    const facts = navResumeFacts(feed.store.get(), controller.combat.state(), recentAttackers, position, t, combatConfig.navResume);
    const questId = navResume.tick(t, facts);
    if (questId !== null) questNav.navigate(questId);
  };
  // 伤害数字：下行到达时只记事实，下一帧按受击者当时的位置生成。
  /** 待画的伤害与治疗数字；sourceId 是出手者（斜飘方向用，治疗没有）。 */
  const pendingDamage: ((DamageFact & { readonly sourceId: bigint }) | (HealFact & { readonly heal: true }) | { readonly resist: ControlResistReason; readonly targetId: bigint; readonly sourceId: bigint })[] = [];
  const offDamage = feed.subscribeDownlink((m) => {
    const { payload } = m.envelope;
    if (payload.case !== "worldTickUpdate") return;
    for (const ev of payload.value.events) {
      if (ev.event.case === "channelInterrupted") {
        const text = channelInterruptNotice(ev.event.value, feed.store.get().self?.entityId ?? 0n);
        if (text !== null) hooks.onChannelNotice?.(text);
        continue;
      }
      if (ev.event.case === "channelCompleted") {
        const toast = channelCompleteNotice(ev.event.value, feed.store.get().self?.entityId ?? 0n);
        if (toast !== null) hooks.onChannelNotice?.(toast.text, toast.kind);
        continue;
      }
      if (ev.event.case === "healDone") {
        const h = ev.event.value;
        pendingDamage.push({ heal: true, targetId: h.targetEntityId, amount: h.amount, critical: h.critical });
        continue;
      }
      if (ev.event.case === "controlResisted") {
        // 控制被抵抗（P2-S07j）：霸体挡控时在目标身上飘“免控”（E01 裁定⑤）。
        const r = ev.event.value;
        pendingDamage.push({ resist: r.reason, targetId: r.targetEntityId, sourceId: r.sourceEntityId });
        continue;
      }
      if (ev.event.case === "entityDied") {
        entities.died(ev.event.value.entityId, ev.event.value.killerEntityId);
        continue;
      }
      if (ev.event.case !== "damageDealt") continue;
      const d = ev.event.value;
      pendingDamage.push({ sourceId: d.sourceEntityId, targetId: d.targetEntityId, critical: d.critical, damageType: d.damageType, shieldAbsorbed: d.shieldAbsorbed, hpDamage: d.hpDamage });
      selectAttacker(d.sourceEntityId, d.targetEntityId);
      if (isSelfHpHit(d, feed.store.get().self?.entityId ?? null)) hooks.onSelfHit?.();
    }
  });
  let position: { x: number; y: number; facingMdeg?: number } = { x: spawn.xMm / 1000, y: spawn.yMm / 1000 };
  const toWorldPoint = (clientX: number, clientY: number): { x: number; y: number } => {
    const l = scene.toLogical(clientX, clientY);
    return screenToWorld(l.sx, l.sy, 0);
  };

  let armedIndex = 0;
  /** 鼠标最后在画面上的窗口位置；点技能图标释放时按它朝鼠标放。 */
  let lastPointer: { readonly x: number; readonly y: number } | null = null;
  /** 对鼠标位置放第 index 个门派技能位；该位没有技能返回 false。 */
  const castSkillAt = (index: number, pointer: { readonly x: number; readonly y: number } | null): boolean => {
    const self = feed.store.get().self;
    const id = self === null ? undefined : classSkillIdAt(self, index);
    if (self === null || id === undefined) return false;
    const display = skillDisplayOf(self, id);
    const aim = keyboardAim(pointer === null ? null : toWorldPoint(pointer.x, pointer.y), position, display.rangeM);
    castWithApproach(display, controller.combat, (a) => controller.skills.cast(id, a), aim);
    return true;
  };

  /** Tab 或目标按钮切换目标；设置开了“选中后自动普攻”且选中的是怪物时立即普攻（左键点怪不经过这里）。 */
  const cycleTarget = (): void => {
    navResume.manual();
    const id = pickCycleTarget(feed.store.get(), position, controller.combat.state().selected, { attackers: attackersNow(), maxRangeMm: combatConfig.cycleRangeM * 1000 });
    if (id === null || !controller.combat.select(id)) return;
    const hostile = feed.store.get().entities.get(id)?.kind === EntityKind.MONSTER;
    if (shouldAttackOnSelect(autoAttackOnSelect, hostile)) controller.combat.attackKey();
  };

  const bindings = (): KeyBindings => deps.keymap?.get() ?? DEFAULT_BINDINGS;
  const recall = createRecallControl({
    channel: () => feed.store.get().self?.channel ?? null,
    send: (p) => feed.sendIntent(p),
    subscribeDownlink: (l) => feed.subscribeDownlink(l),
    onError: (code) => hooks.onRecallError?.(code),
    recallKeys: () => bindings().recall,
  });

  const unbind = bindDom({
    host,
    input: controller.moveInput,
    joystick: createJoystick(protoConfig.joystick, deps.joystickSizes),
    toWorld: (cx, cy) => {
      const l = scene.toLogical(cx, cy);
      return screenToWorld(l.sx, l.sy, 0);
    },
    onJoystick: hooks.onJoystick,
    combat: {
      pick: (cx, cy) => {
        const l = scene.toLogical(cx, cy);
        return pickEntity(entities.pickCandidates(), l, combatConfig.pickBox);
      },
      keys: () => {
        const b = bindings();
        return { attack: b.attack, skills: SKILL_ACTIONS.map((a) => b[a][0] ?? ""), cycle: b.cycle_target };
      },
      skillKey: (index, pointer) => {
        if (castSkillAt(index, pointer)) armedIndex = index;
      },
      // 点 NPC 走服务交互（停下追击，不选为目标）；点别的实体取消在途的 NPC 交互（P2-C14）。
      clickEntity: (id) => {
        if (npcSession.isNpc(id)) {
          controller.combat.directMove();
          npc.click(id);
          return;
        }
        npc.cancel();
        navResume.manual();
        controller.combat.clickEntity(id);
      },
      attackKey: () => {
        navResume.manual();
        controller.combat.attackKey();
      },
      clickMove: () => clickMove,
      cycleTarget: () => cycleTarget(),
      recallKey: (code) => recall.key(code),
      cancelTarget: () => {
        if (!controller.combat.cancelTarget()) hooks.onEscape?.();
      },
      cancelKeys: combatConfig.cancelKeys,
      directMove: () => {
        npc.cancel();
        controller.combat.directMove();
      },
      directMoveEnd: () => controller.combat.directMoveEnd(),
      // 右键放“当前技能”：最近一次用快捷键放过的技能位，默认第一个门派技能（P1-C18）。
      rightCast: (pointer) => void castSkillAt(armedIndex, pointer),
      trackPointer: (pointer) => {
        lastPointer = pointer;
      },
      // 悬停：鼠标变手形，脚下画悬停圈（选中圈更强）。
      hover: (id) => {
        host.style.cursor = id === null ? "" : "pointer";
        entities.setHovered(id);
      },
    },
  });

  // 地面掉落悬停：记下指针的世界逻辑坐标，掉落层每帧据此判定悬停（P2-C13 总指挥意见：第二行只在悬停时显示）。
  let lootPointer: LootPointer = null;
  const onPointerMove = (e: PointerEvent): void => {
    lootPointer = scene.toLogical(e.clientX, e.clientY);
  };
  const onPointerLeave = (): void => {
    lootPointer = null;
  };
  // 左键点到附近的地面掉落：拾取，不走路（捕获阶段先于输入层）；远的照常点地走过去。
  const onLootDown = (e: PointerEvent): void => {
    if (e.button !== 0 || lootLayer === null || deps.loot?.click === undefined) return;
    const id = lootLayer.hovered();
    if (id === null || !deps.loot.click(id)) return;
    e.preventDefault();
    e.stopImmediatePropagation();
  };
  host.addEventListener("pointermove", onPointerMove);
  host.addEventListener("pointerleave", onPointerLeave);
  host.addEventListener("pointerdown", onLootDown, { capture: true });

  const zoom = createZoomController(renderConfig.sceneZoomTransitionMs);
  // 滚轮拉近（总指挥 2026-12-27）：档位读本地设置（换图保留），只认画布上的滚轮。
  const zoomStorage = browserStorage();
  let zoomLevel = readUserZoomLevel(zoomStorage);
  const offWheelZoom = bindWheelZoom(scene.app.canvas, renderConfig.userZoom.wheelStepDelta, (direction) => {
    zoomLevel = stepZoomLevel(zoomLevel, direction);
    writeUserZoomLevel(zoomStorage, zoomLevel);
  });

  let mismatchReported = false;

  // 实体此刻的世界位置（米）：自己取预测位置，其他取插值结果。
  const positionOf = (id: bigint, nowMs: number): { x: number; y: number } | null => {
    const self = feed.store.get().self;
    if (self !== null && self.entityId === id) return position;
    const pose = feed.store.sampleEntity(id, nowMs);
    const mm = pose?.position ?? feed.store.get().entities.get(id)?.position;
    return mm === undefined ? null : { x: mm.xMm / MM_PER_M, y: mm.yMm / MM_PER_M };
  };

  // 表现提示（P1-F03）：施法、命中、持续区域事件 → 表现模块（缺键回退默认）；命中同时让目标闪白抖动。
  const fxStage = createPixiFxStage(scene.layers.fx, palette);
  // 队友特效（P2-C11 设置“队友特效不透明度”）：别的玩家的施放、命中、效果画在单独一层，整层按设置降低不透明度。
  const allyFx = new Container({ label: "fx-ally" });
  scene.layers.fx.addChild(allyFx);
  const allyStage = createPixiFxStage(allyFx, palette);
  const fxPlayer = createWorldFxPlayer((key, error) => console.error("[world] fx failed", key, error));
  const cueBuilder = createCueBuilder({
    selfId: () => feed.store.get().self?.entityId ?? null,
    positionOf: (id) => {
      const p = positionOf(id, now());
      return p === null ? null : { xMm: Math.round(p.x * MM_PER_M), yMm: Math.round(p.y * MM_PER_M) };
    },
  });
  // 打击感（P1 v0.1）：顿帧只冻结表现时间（动作与他人插值显示），震屏只移动画面；状态层、预测与网络照常。
  const feel = createFeelDriver(feed.store, entities);
  const offFx = feed.subscribeDownlink((m) => {
    const { payload } = m.envelope;
    if (payload.case !== "worldTickUpdate") return;
    for (const ev of payload.value.events) {
      const out = cueBuilder.onEvent(ev, m.envelope.serverTick);
      const state = feed.store.get();
      const selfId = state.self?.entityId ?? null;
      for (const cue of out.cues) void fxPlayer.play(cue, dimmedAsAlly(cue, selfId, state.entities, (id) => allyOfEntity(state.entities, id)) ? allyStage : fxStage);
      feel.apply(out, now());
    }
  });

  // 预警与伤害数字：预警紧接 tracker.update 同一帧画出，visible 埋点据此才算“实际渲染”。
  const presentCombatFx = (state: ReturnType<typeof feed.store.get>, t: number): void => {
    fxStage.frame(t);
    clickMark.frame(now());
    allyStage.frame(t);
    const sources: CastSource[] = [...state.entities.values()].map((e) => ({ entityId: e.id, casting: e.casting }));
    if (state.self !== null) sources.push({ entityId: state.self.entityId, casting: state.self.casting });
    const update = telegraphs.update(sources, state.self?.entityId ?? null, t, deps.latencyMs());
    const draws: TelegraphDraw[] = [];
    const dangers: DangerSource[] = [];
    for (const v of update.views) {
      const target = v.shape.targetEntityId === 0n ? null : positionOf(v.shape.targetEntityId, t);
      const geometry = telegraphGeometry(v.shape, target);
      const countdown = countdownShape(v.shape, v.progress);
      const casterRank = state.entities.get(v.casterId)?.rank ?? MonsterRank.UNSPECIFIED;
      const ground = drawsGroundTelegraph({ heavy: v.heavy, windupMs: v.windupMs, casterRank, hostile: v.hostile });
      if (geometry !== null && ground) draws.push({ geometry, hostile: v.hostile, progress: v.progress, countdown: countdown === null ? null : telegraphGeometry(countdown, target), edge: zoneEdgeOf(v.shape.cueId) });
      const worthy = promptWorthy({ heavy: v.heavy, windupMs: v.windupMs, casterRank });
      dangers.push({ hostile: v.hostile, worthy, geometry, targetId: v.shape.targetEntityId, remainingMs: v.remainingMs });
    }
    // 非技能伤害区域的地面预警（P2-C23）：与技能预警同一套画法，按服务端时刻显示到生效时刻。
    for (const g of groundWarningViews(state.groundWarnings, feed.store.serverUnixMs(t))) {
      const geometry = telegraphGeometry(g.shape, null);
      const countdown = countdownShape(g.shape, g.progress);
      if (geometry !== null) draws.push({ geometry, hostile: true, progress: g.progress, countdown: countdown === null ? null : telegraphGeometry(countdown, null), edge: zoneEdgeOf(g.shape.cueId) });
      dangers.push({ hostile: true, worthy: false, geometry, targetId: 0n, remainingMs: g.remainingMs });
    }
    telegraphLayer.show(draws);
    areaLayer.show(groundAreaDraws(groundAreaViewsOf(state.groundAreas, feed.store.serverUnixMs(t)), areaPalette));
    danger = dangerLinger.step(dangerPromptOf(dangers, state.self?.entityId ?? null, position), t);
    control = controlLinger.step(controlOf(state.self?.effects ?? [], feed.store.serverUnixMs(t)), t);
    for (const end of update.ended) deps.telemetry.emit(telegraphVisibleEvent(end, scene.app.ticker.FPS));
    for (const fact of pendingDamage.splice(0)) {
      if (!damageOn) continue;
      const at = positionOf(fact.targetId, t);
      if (at === null) continue;
      const selfId = state.self?.entityId ?? null;
      // 斜飘方向（伤害数字二改）：打出去的往远离自己的一侧，自己受到的往远离出手者的一侧。
      const refId = fact.targetId === selfId && "sourceId" in fact ? fact.sourceId : selfId;
      const ref = refId === null ? null : positionOf(refId, t);
      const side = ref === null ? 1 : floatSide(worldToScreen(at).sx, worldToScreen(ref).sx);
      const specs = "heal" in fact ? healFloatersOf(fact) : "resist" in fact ? resistFloatersOf(fact.resist, lookupCopy) : floatersOf(fact, selfId);
      damageLayer.spawn(fact.targetId, specs, at, t, entities.bodyHeightOf(fact.targetId), side);
    }
    damageLayer.frame(t);
  };

  const gpu = gpuLabel(rendererName(scene.app.renderer));
  const perfDisplay = (): PerfDisplay => ({
    dpr: window.devicePixelRatio,
    canvas_w: scene.app.canvas.width,
    canvas_h: scene.app.canvas.height,
    render_resolution: scene.resolution(),
    gpu_renderer: gpu,
    frame_cap: frameCap,
  });
  const perf = createPerfSampler({
    intervalMs: telemetryConfig.perfIntervalMs,
    scene: "world",
    sampleRate: telemetryConfig.sampleRates["client.performance.sampled"],
    foreground: () => document.visibilityState === "visible",
    memoryMb: heapMb,
    emit: (e) => deps.telemetry.emit(e),
    display: perfDisplay,
  });

  const frame = (): void => {
    const t = now();
    const dt = scene.app.ticker.deltaMS;
    perf.frame(dt, t);
    controller.frame(dt, t);
    npc.tick();
    tickNavResume(t);
    const state = feed.store.get();
    if (!mismatchReported && state.phase === "ready" && state.mapContentHash !== bake.contentHash) {
      mismatchReported = true;
      hooks.onNotice("map-mismatch");
    }
    const view = controller.selfView(t);
    if (view) position = { x: view.x, y: view.y, facingMdeg: view.facingMdeg };
    const ui = uiScaleFor(scene.worldScale());
    entities.setUiScale(ui);
    damageLayer.setUiScale(ui);
    if (lootLayer !== null && deps.loot !== undefined) lootLayer.frame(deps.loot.read(), deps.loot.now(), ui, lootPointer);
    const points = interactPointsOf(state.self?.quests ?? [], state.mapId);
    interactRings.frame(points, nearestPointId(points, position, INTERACT_NEAR_M), t, motion(t));
    entities.frame(feel.present(t), view, controller.combat.state().selected);
    presentCombatFx(state, t);
    const factor = userZoomFactor(zoomLevel);
    zoom.setTarget(combinedZoom(sceneZoomAt(map, position), factor));
    telegraphLayer.setStrokeScale(1 / factor);
    areaLayer.setStrokeScale(1 / factor);
    zoom.tick(dt);
    const shake = feel.shake(t);
    scene.setShake(shake.dx, shake.dy);
    scene.follow(position, zoom.current());
  };
  scene.app.ticker.add(frame);

  return {
    scene,
    position: () => position,
    selected: () => controller.combat.state().selected,
    cycleTarget,
    castSkill(cast) {
      const self = feed.store.get().self;
      if (self === null) return;
      if (cast.skillId === self.basicAttackSkillId) controller.combat.attackKey();
      else {
        const pointer = lastPointer === null ? null : toWorldPoint(lastPointer.x, lastPointer.y);
        const display = skillDisplayOf(self, cast.skillId);
        castWithApproach(display, controller.combat, (a) => controller.skills.cast(cast.skillId, a), hudCastAim(cast.aim, pointer, position, display.rangeM));
      }
    },
    previewAim(preview) {
      if (preview === null || preview.cancel) {
        aimLayer.show(null);
        return;
      }
      aimLayer.show(previewGeometry(skillDisplayOf(feed.store.get().self, preview.skillId), position, toWorldAim({ kind: "drag", ...preview })));
    },
    skillUi: () => controller.skills.ui(),
    danger: () => danger,
    control: () => control,
    toggleRecall: () => recall.toggle(),
    unitCount: () => entities.visibleCount(),
    setHovered: (id) => entities.setHovered(id),
    setTalkingNpc: (id) => entities.setTalkingNpc(id),
    setZonesVisible: (v) => scene.setZonesVisible(v),
    npc,
    questNav,
    screenOf(entityId, heightM) {
      const p = positionOf(entityId, now());
      if (p === null) return null;
      const s = worldToScreen({ x: p.x, y: p.y, z: heightM });
      return scene.toClient(s.sx, s.sy);
    },
    screenAt(x, y, heightM) {
      const s = worldToScreen({ x, y, z: heightM });
      return scene.toClient(s.sx, s.sy);
    },
    display,
    controls,
    corrections: () => controller.corrections(),
    halt() {
      controller.halt();
    },
    destroy() {
      alive = false;
      offProbe();
      offWheelZoom();
      unbind();
      host.removeEventListener("pointermove", onPointerMove);
      host.removeEventListener("pointerdown", onLootDown, { capture: true });
      host.removeEventListener("pointerleave", onPointerLeave);
      offDamage();
      offFx();
      recall.dispose();
      questNav.dispose();
      fxStage.destroy();
      allyStage.destroy();
      telegraphLayer.destroy();
      areaLayer.destroy();
      damageLayer.destroy();
      lootLayer?.destroy();
      interactRings.destroy();
      aimLayer.destroy();
      controller.destroy();
      npcSession.dispose();
      scene.app.ticker.remove(frame);
      scene.destroy();
    },
  };
}

/** WebGL 渲染器的 GPU 型号（性能采样用）；取不到时为空。 */
function rendererName(renderer: object): string | null {
  const gl = "gl" in renderer ? renderer.gl : null;
  if (!(gl instanceof WebGLRenderingContext) && !(typeof WebGL2RenderingContext !== "undefined" && gl instanceof WebGL2RenderingContext)) return null;
  const ext = gl.getExtension("WEBGL_debug_renderer_info");
  const name: unknown = gl.getParameter(ext === null ? gl.RENDERER : ext.UNMASKED_RENDERER_WEBGL);
  return typeof name === "string" ? name : null;
}

