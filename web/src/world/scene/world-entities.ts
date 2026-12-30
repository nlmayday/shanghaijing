// 世界里的实体显示：自己、其他玩家、怪物。显示对象数量由状态层实体表决定，进出走对象池；
// 位置取状态层的插值结果（自己取预测器的位置），每帧按脚底位置排序（world-projection.md §3）。
// P1 v0.1：动作（出招、受击、死亡）由服务端事件驱动，受击推开与后仰只是身体的表现偏移，不改实体位置；
// 头顶内容按界面系数保持屏幕大小；悬停与选中各有标记，选中更强。
import { overheadShown } from "./overhead-rule";
import type { Container, Graphics, RenderLayer } from "pixi.js";
import type { AssetLoader } from "../../assets/loader";
import type { ResourceId } from "../../assets/manifest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { GroundAreaStance, LifeState } from "../../gen/shj/v1/world_combat_pb";
import { MoveState } from "../../gen/shj/v1/world_pb";
import type { WorldStore } from "../../state/world";
import type { WorldEntity } from "../../state/world/types";
import type { SelfView } from "../assemble";
import type { HitStrength } from "../fx/anim";
import type { CastFact } from "../fx/cues";
import fxConfig from "../fx/fx-config.json";
import { deathPose } from "../fx/death-pose";
import { selfWhite } from "../fx/self-hit";
import { createStunMarks, createStunRing, drawStunRing, stunSway, type StunShow } from "../fx/stun-mark";
import { controlOf, hasSuperArmor } from "../control-state";
import { createArmorGlow, drawArmorGlow } from "../fx/armor-glow";
import type { EffectState } from "../../gen/shj/v1/world_combat_pb";
import { drawsGroundTelegraph } from "../danger-prompt";
import { hitFeel, type HitFeel } from "../fx/hit-feel";
import type { PickCandidate } from "../input/pick";
import type { WhiteboxMap } from "../map";
import { worldToScreen } from "../projection";
import { needsOutline, sortByFoot, type Footprint, type Sortable } from "../sorting";
import { runCycleFloorMs } from "../sprites/flare-sprite";
import type { LoadedSprite } from "../sprites/sprite-loader";
import { createActor, type Actor } from "./actor";
import { bossPlateRaisePx, platePriority, staggerPlates, type PlateAnchor } from "./overhead-layout";
import { createPlateEase } from "./plate-ease";

/** 名字条错开的优先级：越小越留在原位（选中目标、自己、其他）。 */
import { layersFor, npcLookOf, PLAYER_LAYERS, type SpriteStatus } from "./appearance";
import { facingScreenDir, npcFaceDir } from "./facing";
import { hoverColorKey, markOf } from "./hover";
import { drawHoverMark, drawSelectMark } from "./markers";
import { affixColor, entityNameParts } from "./overhead-label";
import { createEntitySync } from "./entity-sync";
import type { LimitFilter } from "./limit-filter";
import type { Palette } from "./palette";
import { keepOpaque, occludersOf, occlusionAlpha, type OccluderBox } from "./occlusion";
import renderConfig from "../render-config.json";
import { createUnitAnims, type ScreenDir } from "./unit-anims";
import { drawLandmark, LANDMARK_HALF_M } from "./whitebox";
import type { FitLookup } from "./landmark-art";
import { startLandmarkArt } from "./landmark-art-layer";
import type { BakedMarker, BakedProp } from "../predict/bake-types";
import { entityAlpha, isPickable, unitEntities } from "./phantom";

const MM_PER_M = 1000;
const ALWAYS: LimitFilter = () => true;
/** 屏幕位移小于它不算在走（像素）。 */
const MOVING_EPS_PX = 0.05;
/** 不知道受击方向时向右推开。 */
const DEFAULT_PUSH: ScreenDir = { x: 1, y: 0 };

interface View {
  readonly actor: Actor;
  /** 上一帧脚底的屏幕位置，用来判断朝向与是否在走。 */
  last: { sx: number; sy: number } | null;
  /** 当前分层（玩家按门派精灵是否到位每帧重选，变了才重绑）。 */
  layers?: readonly ResourceId[] | undefined;
}

interface Entry extends Sortable {
  x: number;
  y: number;
  readonly node: Container;
}

/** 可能挡住自己的对象：包围框与显示节点（地标的透明度每帧重设，单位的每帧由 animate 重设后再乘）。 */
interface Occluder {
  readonly box: OccluderBox;
  readonly node: Container;
  readonly landmark: boolean;
  /** 挡住自己时也不淡化（当前目标、正在打自己的、近身敌对怪物，总指挥 2026-12-29）。 */
  readonly keep?: boolean;
}

/** 遮挡半透明（P1-C19）：挡住自己的对象透明度乘配置系数；只检查自己附近 nearM 米内的对象。
 *  标了 keep 的单位不淡化；返回自己是否被这样的单位挡住（要给自己画描边）。 */
function fadeOccluders(self: OccluderBox | null, items: readonly Occluder[]): boolean {
  const hit = self === null ? new Set<string>() : occludersOf(self, items.map((o) => o.box), renderConfig.occlusion.nearM);
  let hiddenByKept = false;
  for (const o of items) {
    const covering = hit.has(o.box.id);
    if (covering && o.keep === true) hiddenByKept = true;
    const k = occlusionAlpha(covering && o.keep !== true);
    if (o.landmark) o.node.alpha = k;
    else o.node.alpha *= k;
  }
  return hiddenByKept;
}

type ScreenPt = { sx: number; sy: number };

export interface HitInfo {
  readonly sourceId: bigint;
  readonly feel: HitFeel;
}

export interface WorldEntities {
  /** 每帧调用：同步实体表、更新位置、动作与排序。nowMs 是表现时间（顿帧时停住）。 */
  frame(nowMs: number, self: SelfView | null, selected: bigint | null): void;
  /** 调试用（开发构建的 __shjDebug）：此刻画着眩晕灵光环与霸体光晕的实体。 */
  overlays(): { readonly stun: readonly string[]; readonly armor: readonly string[]; readonly bounds: readonly string[] };
  /** 实体头顶名字条底边的高度（世界像素，身高加名字条错开的抬高量）；伤害数字起点据此抬高。不在画面里为 null。 */
  bodyHeightOf(id: bigint): number | null;
  /** 受击反馈：目标播受击、闪白抖动并沿受击方向推开后仰；实体不在显示中则忽略。 */
  hit(id: bigint, strength: HitStrength, nowMs: number, info?: HitInfo): void;
  /** 施放者出招或收招（CastStarted、被打断）。 */
  cast(fact: CastFact, nowMs: number): void;
  /** 怪物死亡（EntityDied）：朝背离击杀者的一侧倒下并淡出，移除后也播完再归还（手感裁定③）。 */
  died(id: bigint, killerId: bigint): void;
  /** 鼠标悬停的实体（输入层按鼠标移动点选后调用）；null 清除。 */
  setHovered(id: bigint | null): void;
  /** 正在对话的 NPC（总指挥 2026-12-31：对话时转向玩家，关掉后转回地图朝向）；null 清除。 */
  setTalkingNpc(id: bigint | null): void;
  /** 界面系数（世界缩放的倒数），头顶名字与血条据此保持屏幕大小。 */
  setUiScale(k: number): void;
  /** 他人与怪物的脚底屏幕位置，给点选用（不含自己）。 */
  pickCandidates(): readonly PickCandidate[];
  /** 当前显示中的实体个数（含自己）。 */
  visibleCount(): number;
  /** 累计新建的显示对象数（对象池之外的增长，测试与调试用）。 */
  createdCount(): number;
}

export interface WorldEntitiesDeps {
  readonly map: WhiteboxMap;
  readonly store: WorldStore;
  readonly sortLayer: Container;
  readonly objectLayer: Container;
  readonly overlay: Container;
  readonly loader: AssetLoader<LoadedSprite>;
  readonly palette: Palette;
  /** 头顶名字条画到的名字层（预警之上）。 */
  readonly labelLayer?: RenderLayer;
  /** 大屏上限框过滤（scene/limit-filter.ts）：框外的他人与怪物整个不画（身体、名字条、血条），也不能点选。 */
  readonly inLimit?: () => LimitFilter;
  /** 真地图的地标美术：烘焙标记与图片加载器（scene/landmark-art-layer.ts）。不给就不画。 */
  readonly landmarkArt?: { readonly markers: readonly BakedMarker[]; readonly props?: readonly BakedProp[]; readonly fits?: Promise<FitLookup>; readonly loader: Pick<AssetLoader<HTMLImageElement>, "get"> };
}

const KIND: Readonly<Partial<Record<EntityKind, "player" | "dummy" | "npc">>> = { [EntityKind.PLAYER]: "player", [EntityKind.DUMMY]: "dummy", [EntityKind.NPC]: "npc" };
const kindOf = (k: EntityKind): "player" | "monster" | "dummy" | "npc" => KIND[k] ?? "monster";

const nameSourceOf = (e: WorldEntity) => ({ name: e.name, templateId: e.templateId, kind: kindOf(e.kind), npcId: e.npcId, affixNameKey: e.affixNameKey });

const place = (node: Container, x: number, y: number): ScreenPt => {
  const p = worldToScreen({ x, y });
  node.position.set(p.sx, p.sy);
  return p;
};

function screenDirOf(view: View, now: ScreenPt): { x: number; y: number } | null {
  const last = view.last;
  view.last = now;
  if (!last) return null;
  const dx = now.sx - last.sx;
  const dy = now.sy - last.sy;
  return Math.hypot(dx, dy) > MOVING_EPS_PX ? { x: dx, y: dy } : null;
}

function unitDir(from: ScreenPt | undefined, to: ScreenPt | undefined): ScreenDir | null {
  if (!from || !to) return null;
  const dx = to.sx - from.sx;
  const dy = to.sy - from.sy;
  const len = Math.hypot(dx, dy);
  return len > MOVING_EPS_PX ? { x: dx / len, y: dy / len } : null;
}

function landmarkFootprints(map: WhiteboxMap): Footprint[] {
  return map.landmarks.map((lm) => ({
    x: lm.x,
    y: lm.y,
    halfWidthPx: worldToScreen({ x: LANDMARK_HALF_M, y: -LANDMARK_HALF_M }).sx,
    heightPx: -worldToScreen({ x: 0, y: 0, z: lm.heightM }).sy,
  }));
}

export function createWorldEntities(deps: WorldEntitiesDeps): WorldEntities {
  const { map, store, sortLayer, loader, palette } = deps;
  /** 头顶名字：词缀前缀按品阶色单独一段（P2-C24），名字保持原色。 */
  const setInfoOf = (actor: Actor, e: WorldEntity): void => {
    const { affix, base } = entityNameParts(nameSourceOf(e));
    actor.setInfo(base, e.hp, e.hpMax, affix === "" ? undefined : { text: affix, color: affixColor(e.rank, palette) });
    actor.setPlateRank(e.kind === EntityKind.MONSTER ? e.rank : undefined);
  };
  const landmarkFoot: Footprint[] = landmarkFootprints(map);
  const landmarkEntries: Entry[] = map.landmarks.map((lm) => {
    const node = drawLandmark(lm.heightM, palette);
    place(node, lm.x, lm.y);
    sortLayer.addChild(node);
    return { id: `lm-${lm.id}`, x: lm.x, y: lm.y, node };
  });
  const landmarkOccluders: Occluder[] = landmarkEntries.map((e, i) => {
    const f = landmarkFoot[i] as Footprint;
    return { box: { id: e.id, x: f.x, y: f.y, halfWidthPx: f.halfWidthPx, heightPx: f.heightPx }, node: e.node, landmark: true };
  });
  // 真地图的地标美术：图到了才加进排序、遮挡与轮廓判定（没图的标记不画）。
  if (deps.landmarkArt) {
    startLandmarkArt({
      ...deps.landmarkArt,
      palette,
      parent: sortLayer,
      onReady: (lm) => {
        place(lm.node, lm.x, lm.y);
        sortLayer.addChild(lm.node);
        landmarkEntries.push({ id: lm.id, x: lm.x, y: lm.y, node: lm.node });
        landmarkFoot.push(lm.footprint);
        landmarkOccluders.push({ box: { id: lm.id, ...lm.footprint }, node: lm.node, landmark: true });
      },
    });
  }

  const statusOf = (id: ResourceId): SpriteStatus => loader.peek(id).status;
  /** 分层变了才重绑（玩家的门派精灵加载完成或确认缺失时会变）。 */
  const bindLayers = (view: View, layers: readonly ResourceId[], tints?: readonly (number | null)[]): void => {
    const prev = view.layers;
    if (prev !== undefined && prev.length === layers.length && prev.every((id, i) => id === layers[i])) return;
    view.layers = layers;
    view.actor.setLayers(layers, tints);
  };
  /** NPC 临时外观的染色（palette 键换成数值）；没有表的 NPC 不染。 */
  const npcTints = (npcId: string): readonly (number | null)[] | undefined => npcLookOf(npcId)?.tints.map((k) => (k === null ? null : palette[k]));
  /** 实体的外观层：NPC 有正式精灵就单层不染，没有图时用临时外观表并染色。每帧调（精灵加载结果出来后换）。 */
  const bindEntity = (view: View, e: WorldEntity): void => {
    const layers = layersFor(e, statusOf);
    const look = e.kind === EntityKind.NPC ? npcLookOf(e.npcId) : null;
    bindLayers(view, layers, look !== null && layers === look.layers ? npcTints(e.npcId) : undefined);
  };
  const selfActor = createActor("self", loader, palette, { overhead: true, ...(deps.labelLayer === undefined ? {} : { labelLayer: deps.labelLayer }) });
  selfActor.setLayers(PLAYER_LAYERS);
  selfActor.setVisible(false);
  sortLayer.addChild(selfActor.node);
  deps.overlay.addChild(selfActor.ghost);
  const selfView: View = { actor: selfActor, last: null };
  const selfEntry: Entry = { id: "self", x: 0, y: 0, node: selfActor.node };

  const hoverMark = drawHoverMark();
  const selectMark = drawSelectMark(palette);
  deps.objectLayer.addChild(hoverMark, selectMark);

  const anims = createUnitAnims();
  /** 正在播死亡表现的怪物：atMs 在下一帧按表现时间填上；side 倒向（背离击杀者）。 */
  const deaths = new Map<bigint, { atMs: number | null; side: -1 | 1; killer: bigint }>();
  const sideAway = (id: bigint, killer: bigint): -1 | 1 => {
    const me = feet.get(id);
    const from = feet.get(killer) ?? (store.get().self?.entityId === killer ? selfFoot : undefined);
    return me === undefined || from === undefined || me.sx >= from.sx ? 1 : -1;
  };
  /** 播一帧死亡表现；播完返回 true。 */
  const poseDeath = (id: bigint, actor: Actor, nowMs: number): boolean => {
    const d = deaths.get(id);
    if (d === undefined) return false;
    if (d.atMs === null) {
      d.atMs = nowMs;
      d.side = sideAway(id, d.killer);
    }
    const p = deathPose(nowMs - d.atMs, d.side);
    actor.react(0, 0, 0, p.tilt);
    actor.node.alpha = p.alpha;
    actor.setOverheadVisible(false);
    return p.done;
  };
  let selfFoot: ScreenPt | undefined;
  const feet = new Map<bigint, ScreenPt>();
  /** 每个单位最后的朝向（出手前倾在没有目标时按它）。 */
  const faceDirs = new Map<bigint, ScreenDir>();
  /** 被硬控的灵光环（E01 裁定③）：显示时长记录、每个实体一个图形、这一帧显示中的。 */
  const stunMarks = createStunMarks();
  const stunRings = new Map<bigint, Graphics>();
  const stunShown = new Set<bigint>();
  const armorGlows = new Map<bigint, Graphics>();
  /** 名字条错开量的缓动（手感裁定⑥：击杀时其余名字条不瞬跳）。 */
  const plateEase = createPlateEase();
  const plateIds = new Set<bigint>();
  const players = new Set<bigint>();
  let hovered: bigint | null = null;
  let talkingNpc: bigint | null = null;
  let uiScale = 1;

  const sync = createEntitySync<View, WorldEntity>({
    create: () => {
      const actor = createActor("unit", loader, palette, { overhead: true, ...(deps.labelLayer === undefined ? {} : { labelLayer: deps.labelLayer }) });
      sortLayer.addChild(actor.node);
      return { actor, last: null };
    },
    keep: (id, e) => e.kind === EntityKind.MONSTER && deaths.has(id),
    enter: (v, e) => {
      v.last = null;
      anims.forget(e.id);
      deaths.delete(e.id);
      v.layers = undefined;
      bindEntity(v, e);
      setInfoOf(v.actor, e);
      // 服务 NPC 头顶带服务标记（P2-C14），一眼看出能点开服务。
      v.actor.setServiceMark(e.kind === EntityKind.NPC);
      // NPC 按服务端出生朝向站（w01 v3，facing_deg）；走动后按移动方向。
      if (e.kind === EntityKind.NPC) v.actor.face(facingScreenDir(e.facingMdeg));
      v.actor.setVisible(true);
    },
    leave: (v) => v.actor.setVisible(false),
  });

  /** 一个单位这一帧的动作、受击偏移与朝向。 */
  const effectsOf = (id: bigint): readonly EffectState[] => {
    const state = store.get();
    return (state.self?.entityId === id ? state.self.effects : state.entities.get(id)?.effects) ?? [];
  };
  /** 此刻是否被硬控（服务端下发的状态归类为 hard，E01 裁定③）。 */
  const hardControlled = (id: bigint, nowMs: number): boolean => controlOf(effectsOf(id), store.serverUnixMs(nowMs))?.kind === "hard";
  /** 霸体光晕（E01 裁定⑤）：有霸体分类的状态时画在身体后面，没有时收掉。 */
  const showArmorGlow = (id: bigint, actor: Actor, alive: boolean, nowMs: number): void => {
    const on = alive && hasSuperArmor(effectsOf(id), store.serverUnixMs(nowMs));
    let g = armorGlows.get(id);
    if (!on) {
      if (g !== undefined) {
        g.destroy();
        armorGlows.delete(id);
      }
      return;
    }
    if (g === undefined || g.destroyed) {
      g = createArmorGlow(actor.node);
      armorGlows.set(id, g);
    }
    drawArmorGlow(g, actor.halfWidthPx, actor.heightPx, nowMs, palette["super-armor"]);
  };
  /** 显示或收起头顶灵光环；这一帧显示中的记进 stunShown，帧末收掉其余的。 */
  const showStunRing = (id: bigint, actor: Actor, stun: StunShow | null, k: number): void => {
    if (stun === null) return;
    stunShown.add(id);
    let g = stunRings.get(id);
    if (g === undefined || g.destroyed) {
      g = createStunRing(actor.node);
      stunRings.set(id, g);
    }
    g.position.set(0, -actor.heightPx * fxConfig.stun.headFraction);
    g.scale.set(k);
    drawStunRing(g, stun.ageMs, palette["fx-sword"]);
  };

  const animate = (id: bigint, actor: Actor, foot: ScreenPt, alive: boolean, moving: { x: number; y: number } | null, nowMs: number, speedMmPerS = 0, minCycleMs = 0): void => {
    anims.life(id, alive, nowMs);
    feet.set(id, foot);
    actor.setUiScale(uiScale);
    const r = anims.reactOf(id, nowMs);
    const target = anims.castTargetOf(id, nowMs);
    const toward = target === null ? null : unitDir(foot, feet.get(target));
    if (toward) actor.face(toward);
    const facing = toward ?? moving ?? faceDirs.get(id) ?? DEFAULT_PUSH;
    faceDirs.set(id, facing);
    // 玩家出手的程序前倾（手感裁定⑨）：朝出招方向挪一点、前倾一点，叠在受击偏移上。
    const lean = anims.leanOf(id, nowMs);
    const leanDx = facing.x * lean * fxConfig.actions.leanPx;
    const leanDy = facing.y * lean * fxConfig.actions.leanPx;
    const leanTilt = (facing.x >= 0 ? 1 : -1) * lean * fxConfig.actions.leanTiltDeg * (Math.PI / 180);
    // 怪物前摇蓄力（E01 裁定②）：按前摇进度提亮，与受击闪白取大。
    const white = Math.max(r?.white ?? 0, anims.chargeOf(id, nowMs) * fxConfig.actions.chargeWhitePeak);
    // 被硬控（E01 裁定③）：头顶灵光环，人物略暗、左右轻晃；至少显示 minShowMs。
    const stun = stunMarks.update(id, alive && hardControlled(id, nowMs), nowMs);
    const sway = stun === null ? 0 : stunSway(stun.ageMs);
    showStunRing(id, actor, stun, uiScale);
    showArmorGlow(id, actor, alive, nowMs);
    actor.react(selfWhite(white, actor === selfActor), (r?.dx ?? 0) + leanDx + sway, (r?.dy ?? 0) + leanDy, (r?.tilt ?? 0) + leanTilt, stun === null ? 0 : fxConfig.stun.dim);
    actor.node.alpha = alive ? 1 : fxConfig.actions.deadAlpha;
    actor.pose(nowMs, alive ? moving : null, { ...anims.frameOf(id, nowMs, alive && moving !== null), speedMmPerS, minCycleMs });
  };

  const showMarks = (selected: bigint | null): void => {
    hoverMark.visible = false;
    selectMark.visible = false;
    for (const id of [selected, hovered]) {
      if (id === null) continue;
      const at = feet.get(id);
      const e = store.get().entities.get(id);
      if (!at || !e) continue;
      const mark = markOf(id, hovered, selected) === "selected" ? selectMark : hoverMark;
      if (mark === hoverMark) hoverMark.tint = palette[hoverColorKey(kindOf(e.kind))];
      mark.visible = true;
      mark.position.set(at.sx, at.sy);
    }
  };

  let picks: PickCandidate[] = [];
  /** 这一帧显示中的头顶名字条（错开用），每帧重填。 */
  const plates: (PlateAnchor & { readonly actor: Actor })[] = [];
  /** 最近打中自己的单位与时刻（遮挡不淡化用）；只留 attackerMs 内的。 */
  const attackers = new Map<bigint, number>();

  const frameOthers = (nowMs: number, entries: Entry[], occluders: Occluder[], selected: bigint | null, me: SelfView | null): void => {
    const nextPicks: PickCandidate[] = [];
    players.clear();
    const inLimit = deps.inLimit?.() ?? ALWAYS;
    sync.forEach((id, view, e) => {
      const pose = store.sampleEntity(id, nowMs);
      const x = (pose?.position.xMm ?? e.position.xMm) / MM_PER_M;
      const y = (pose?.position.yMm ?? e.position.yMm) / MM_PER_M;
      const foot = place(view.actor.node, x, y);
      const inside = inLimit(foot);
      view.actor.setVisible(inside);
      if (!inside) {
        feet.delete(id);
        return;
      }
      const dir = screenDirOf(view, foot);
      if (e.kind === EntityKind.PLAYER) players.add(id);
      setInfoOf(view.actor, e);
      const isPlayer = e.kind === EntityKind.PLAYER;
      const shown = overheadShown({ isPlayer, isSelf: false, isNpc: e.kind === EntityKind.NPC, selected: id === selected, hovered: id === hovered, hp: e.hp, hpMax: e.hpMax, dead: e.lifeState !== LifeState.ALIVE });
      view.actor.setOverheadVisible(shown);
      const plateBase = view.actor.heightPx + (e.kind === EntityKind.MONSTER ? bossPlateRaisePx(e.rank, view.actor.heightPx) : 0);
      if (shown) plates.push({ id, x: foot.sx, y: foot.sy - plateBase, priority: platePriority(id, store.get().self?.entityId ?? 0n, selected ?? null), actor: view.actor, widthPx: view.actor.nameWidthPx() });
      if (e.kind === EntityKind.PLAYER || e.kind === EntityKind.NPC) bindEntity(view, e);
      if (e.kind === EntityKind.NPC) view.actor.face(npcFaceDir(foot, e.facingMdeg, id === talkingNpc, selfFoot ?? null));
      animate(id, view.actor, foot, e.lifeState === LifeState.ALIVE, e.moveState !== MoveState.IDLE ? dir : null, nowMs, e.speedMmS, runCycleFloorMs(kindOf(e.kind)));
      view.actor.node.alpha *= entityAlpha(e.kind);
      if (e.kind === EntityKind.MONSTER && e.lifeState !== LifeState.ALIVE && !deaths.has(id)) deaths.set(id, { atMs: null, side: 1, killer: 0n });
      if (e.kind === EntityKind.MONSTER) poseDeath(id, view.actor, nowMs);
      entries.push({ id: String(id), x, y, node: view.actor.node });
      const hostileMonster = e.kind === EntityKind.MONSTER && e.stance !== GroundAreaStance.FRIENDLY;
      const distM = me === null ? Infinity : Math.hypot(x - me.x, y - me.y);
      const keep = keepOpaque({ isTarget: id === selected, hostileMonster, distM, attackedMeAtMs: attackers.get(id) ?? null }, nowMs);
      occluders.push({ box: { id: String(id), x, y, ...view.actor.extentPx() }, node: view.actor.node, landmark: false, keep });
      if (isPickable(e.kind)) nextPicks.push({ id, sx: foot.sx, sy: foot.sy });
    });
    picks = nextPicks;
  };

  /** 自己这一帧；返回自己的身体包围框（遮挡半透明用），不显示时为 null。 */
  const frameSelf = (nowMs: number, self: SelfView | null, entries: Entry[]): OccluderBox | null => {
    const me = store.get().self;
    if (!self || !me) {
      selfActor.setVisible(false);
      return null;
    }
    selfActor.setVisible(true);
    const foot = place(selfActor.node, self.x, self.y);
    selfFoot = foot;
    place(selfActor.ghost, self.x, self.y);
    selfActor.setInfo(me.name, me.hp, me.hpMax);
    plates.push({ id: me.entityId, x: foot.sx, y: foot.sy - selfActor.heightPx, priority: platePriority(me.entityId, me.entityId, null), actor: selfActor, widthPx: selfActor.nameWidthPx() });
    bindLayers(selfView, layersFor({ kind: EntityKind.PLAYER, templateId: "", classId: me.classId }, statusOf));
    animate(me.entityId, selfActor, foot, me.lifeState === LifeState.ALIVE, screenDirOf(selfView, foot), nowMs, me.effectiveMoveSpeedMmS, runCycleFloorMs("player"));
    selfActor.ghost.visible = needsOutline({ x: self.x, y: self.y, halfWidthPx: selfActor.halfWidthPx, heightPx: selfActor.heightPx }, landmarkFoot);
    selfEntry.x = self.x;
    selfEntry.y = self.y;
    entries.push(selfEntry);
    return { id: selfEntry.id, x: self.x, y: self.y, halfWidthPx: selfActor.halfWidthPx, heightPx: selfActor.heightPx };
  };

  return {
    hit(id, strength, nowMs, info) {
      if (info !== undefined && id === store.get().self?.entityId) attackers.set(info.sourceId, nowMs);
      const feel = info?.feel ?? hitFeel(strength, false, false);
      const dir = info === undefined ? null : unitDir(feet.get(info.sourceId), feet.get(id));
      anims.hit(id, strength, feel, dir ?? DEFAULT_PUSH, nowMs);
    },
    died(id, killerId) {
      if (!deaths.has(id)) deaths.set(id, { atMs: null, side: 1, killer: killerId });
    },
    cast(fact, nowMs) {
      if (fact.kind === "cancel") {
        anims.cancel(fact.casterId);
        return;
      }
      const isSelf = store.get().self?.entityId === fact.casterId;
      // 服务端绝对时刻 → 本地：用状态层的服务端时钟估计（P1-S07）。
      const offsetMs = store.serverUnixMs(nowMs) - nowMs;
      const toLocal = offsetMs === -nowMs ? undefined : (unixMs: number): number => unixMs - offsetMs;
      anims.cast(fact, nowMs, isSelf || players.has(fact.casterId), toLocal);
      // 不画地面红圈的小怪普攻：出手时在怪身上闪一下（手感裁定⑧）。
      const caster = store.get().entities.get(fact.casterId);
      if (!isSelf && caster?.kind === EntityKind.MONSTER && !drawsGroundTelegraph({ heavy: fact.heavy === true, windupMs: fact.windupMs, casterRank: caster.rank, hostile: true })) anims.flash(fact.casterId, nowMs);
    },
    bodyHeightOf(id) {
      // 伤害数字从目标胸口起跳（总指挥 2026-12-26 二改，不跟名字条挂钩）：取精灵实际身高。
      return store.get().self?.entityId === id ? selfActor.heightPx : (sync.get(id)?.actor.heightPx ?? null);
    },
    overlays() {
      const boundsOf = (g: Graphics): string => {
        const b = g.getBounds();
        return `${g.label} x${Math.round(b.x)} y${Math.round(b.y)} w${Math.round(b.width)} h${Math.round(b.height)} vis${String(g.visible && (g.parent?.visible ?? false))} a${g.alpha.toFixed(2)} parent=${g.parent?.label ?? "none"} stage=${String(g.parent?.parent?.parent !== null && g.parent?.parent?.parent !== undefined)}`;
      };
      return { stun: [...stunRings.keys()].map(String), armor: [...armorGlows.keys()].map(String), bounds: [...stunRings.values(), ...armorGlows.values()].map(boundsOf) };
    },
    setHovered(id) {
      hovered = id;
    },
    setTalkingNpc(id) {
      talkingNpc = id;
    },
    setUiScale(k) {
      uiScale = k;
    },
    frame(nowMs, self, selected) {
      sync.sync(unitEntities(store.get().entities));
      const entries: Entry[] = [...landmarkEntries];
      const occluders: Occluder[] = [...landmarkOccluders];
      for (const [id, at] of attackers) if (nowMs - at > renderConfig.occlusion.attackerMs) attackers.delete(id);
      plates.length = 0;
      frameOthers(nowMs, entries, occluders, selected, self);
      // 死亡移除后暂留的怪物：原地播完倒下淡出再归还。
      sync.forEachLingering((id, view, e) => {
        if (poseDeath(id, view.actor, nowMs)) {
          sync.release(id);
          deaths.delete(id);
          return;
        }
        entries.push({ id: String(id), x: e.position.xMm / MM_PER_M, y: e.position.yMm / MM_PER_M, node: view.actor.node });
      });
      if (fadeOccluders(frameSelf(nowMs, self, entries), occluders)) selfActor.ghost.visible = true;
      // 投影过近的头顶名字条按屏幕上下错开，选中目标的留在原位（贴身打怪时名字与血条重叠，总指挥 2026-12-02）。
      const lifts = staggerPlates(plates, uiScale);
      plateIds.clear();
      for (const p of plates) {
        plateIds.add(p.id);
        p.actor.setOverheadLift(plateEase.step(p.id, lifts.get(p.id) ?? 0, nowMs));
      }
      plateEase.retain(plateIds);
      for (const [id, g] of stunRings) {
        if (stunShown.has(id)) continue;
        g.destroy();
        stunRings.delete(id);
      }
      stunMarks.retain(stunShown);
      stunShown.clear();
      showMarks(selected);
      const state = store.get();
      for (const id of feet.keys()) if (id !== state.self?.entityId && !state.entities.has(id)) feet.delete(id);
      sortByFoot(entries).forEach((e, i) => {
        e.node.zIndex = i;
      });
    },
    pickCandidates: () => picks,
    visibleCount: () => sync.size() + (selfActor.node.visible ? 1 : 0),
    createdCount: () => sync.created(),
  };
}
