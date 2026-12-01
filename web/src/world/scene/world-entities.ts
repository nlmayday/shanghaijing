// 世界里的实体显示：自己、其他玩家、怪物。显示对象数量由状态层实体表决定，进出走对象池；
// 位置取状态层的插值结果（自己取预测器的位置），每帧按脚底位置排序（world-projection.md §3）。
import type { Container } from "pixi.js";
import type { AssetLoader } from "../../assets/loader";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { LifeState } from "../../gen/shj/v1/world_combat_pb";
import { MoveState } from "../../gen/shj/v1/world_pb";
import type { WorldStore } from "../../state/world";
import type { WorldEntity } from "../../state/world/types";
import type { SelfView } from "../assemble";
import { hitReactPose, type HitStrength } from "../fx/anim";
import type { PickCandidate } from "../input/pick";
import type { WhiteboxMap } from "../map";
import { worldToScreen } from "../projection";
import { needsOutline, sortByFoot, type Footprint, type Sortable } from "../sorting";
import type { LoadedSprite } from "../sprites/sprite-loader";
import { createActor, type Actor } from "./actor";
import { layersFor, PLAYER_LAYERS } from "./appearance";
import { resolveEntityName } from "./overhead-label";
import { createEntitySync } from "./entity-sync";
import { drawTargetMarker } from "./markers";
import type { Palette } from "./palette";
import { drawLandmark, LANDMARK_HALF_M } from "./whitebox";

const MM_PER_M = 1000;
/** 屏幕位移小于它不算在走（像素）。 */
const MOVING_EPS_PX = 0.05;
const DEAD_ALPHA = 0.4;

interface View {
  readonly actor: Actor;
  /** 上一帧脚底的屏幕位置，用来判断朝向与是否在走。 */
  last: { sx: number; sy: number } | null;
}

interface Entry extends Sortable {
  x: number;
  y: number;
  readonly node: Container;
}

export interface WorldEntities {
  /** 每帧调用：同步实体表、更新位置与排序。 */
  frame(nowMs: number, self: SelfView | null, selected: bigint | null): void;
  /** 受击反馈（P1-F03）：目标闪白并抖动，按 fx-config.json 的 hitReact 衰减；实体不在显示中则忽略。 */
  hit(id: bigint, strength: HitStrength, nowMs: number): void;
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
}

const kindOf = (k: EntityKind): "player" | "monster" | "dummy" =>
  k === EntityKind.PLAYER ? "player" : k === EntityKind.DUMMY ? "dummy" : "monster";

const nameOf = (e: WorldEntity): string =>
  resolveEntityName({ name: e.name, templateId: e.templateId, kind: kindOf(e.kind) });

const place = (node: Container, x: number, y: number): { sx: number; sy: number } => {
  const p = worldToScreen({ x, y });
  node.position.set(p.sx, p.sy);
  return p;
};

function screenDirOf(view: View, now: { sx: number; sy: number }): { x: number; y: number } | null {
  const last = view.last;
  view.last = now;
  if (!last) return null;
  const dx = now.sx - last.sx;
  const dy = now.sy - last.sy;
  return Math.hypot(dx, dy) > MOVING_EPS_PX ? { x: dx, y: dy } : null;
}

export function createWorldEntities(deps: WorldEntitiesDeps): WorldEntities {
  const { map, store, sortLayer, loader, palette } = deps;
  const landmarkFoot: Footprint[] = map.landmarks.map((lm) => ({
    x: lm.x,
    y: lm.y,
    halfWidthPx: worldToScreen({ x: LANDMARK_HALF_M, y: -LANDMARK_HALF_M }).sx,
    heightPx: -worldToScreen({ x: 0, y: 0, z: lm.heightM }).sy,
  }));
  const landmarkEntries: Entry[] = map.landmarks.map((lm) => {
    const node = drawLandmark(lm.heightM, palette);
    place(node, lm.x, lm.y);
    sortLayer.addChild(node);
    return { id: `lm-${lm.id}`, x: lm.x, y: lm.y, node };
  });

  const selfActor = createActor("self", loader, palette, { overhead: true });
  selfActor.setLayers(PLAYER_LAYERS);
  selfActor.setVisible(false);
  sortLayer.addChild(selfActor.node);
  deps.overlay.addChild(selfActor.ghost);
  const selfView: View = { actor: selfActor, last: null };
  const selfEntry: Entry = { id: "self", x: 0, y: 0, node: selfActor.node };

  const marker = drawTargetMarker(palette);
  marker.tint = palette.select;
  deps.objectLayer.addChild(marker);

  const sync = createEntitySync<View, WorldEntity>({
    create: () => {
      const actor = createActor("unit", loader, palette, { overhead: true });
      sortLayer.addChild(actor.node);
      return { actor, last: null };
    },
    enter: (v, e) => {
      v.last = null;
      v.actor.setLayers(layersFor(e));
      v.actor.setInfo(nameOf(e), e.hp, e.hpMax);
      v.actor.setVisible(true);
    },
    leave: (v) => v.actor.setVisible(false),
  });

  let picks: PickCandidate[] = [];
  const hits = new Map<bigint, { readonly bornMs: number; readonly strength: HitStrength }>();
  const applyHit = (actor: Actor, id: bigint, nowMs: number): void => {
    const h = hits.get(id);
    if (h === undefined) return;
    const pose = hitReactPose(nowMs - h.bornMs, h.strength);
    if (pose === null) hits.delete(id);
    actor.react(pose?.white ?? 0, pose?.dxPx ?? 0);
  };

  return {
    hit(id, strength, nowMs) {
      hits.set(id, { bornMs: nowMs, strength });
    },
    frame(nowMs, self, selected) {
      const state = store.get();
      sync.sync(state.entities);
      const entries: Entry[] = [...landmarkEntries];
      const nextPicks: PickCandidate[] = [];
      const picked: { at: { sx: number; sy: number } | null } = { at: null };

      sync.forEach((id, view, e) => {
        const pose = store.sampleEntity(id, nowMs);
        const xMm = pose?.position.xMm ?? e.position.xMm;
        const yMm = pose?.position.yMm ?? e.position.yMm;
        const x = xMm / MM_PER_M;
        const y = yMm / MM_PER_M;
        const foot = place(view.actor.node, x, y);
        const dir = screenDirOf(view, foot);
        const moving = e.moveState !== MoveState.IDLE ? dir : null;
        view.actor.setInfo(nameOf(e), e.hp, e.hpMax);
        view.actor.node.alpha = e.lifeState === LifeState.ALIVE ? 1 : DEAD_ALPHA;
        applyHit(view.actor, id, nowMs);
        view.actor.pose(nowMs, moving);
        entries.push({ id: String(id), x, y, node: view.actor.node });
        nextPicks.push({ id, sx: foot.sx, sy: foot.sy });
        if (id === selected) picked.at = foot;
      });
      picks = nextPicks;

      if (self && state.self) {
        selfActor.setVisible(true);
        const foot = place(selfActor.node, self.x, self.y);
        place(selfActor.ghost, self.x, self.y);
        selfActor.setInfo(state.self.name, state.self.hp, state.self.hpMax);
        applyHit(selfActor, state.self.entityId, nowMs);
        selfActor.pose(nowMs, screenDirOf(selfView, foot));
        selfActor.ghost.visible = needsOutline({ x: self.x, y: self.y, halfWidthPx: selfActor.halfWidthPx, heightPx: selfActor.heightPx }, landmarkFoot);
        selfEntry.x = self.x;
        selfEntry.y = self.y;
        entries.push(selfEntry);
      } else {
        selfActor.setVisible(false);
      }

      marker.visible = picked.at !== null;
      if (picked.at) marker.position.set(picked.at.sx, picked.at.sy);
      sortByFoot(entries).forEach((e, i) => {
        e.node.zIndex = i;
      });
    },
    pickCandidates: () => picks,
    visibleCount: () => sync.size() + (selfActor.node.visible ? 1 : 0),
    createdCount: () => sync.created(),
  };
}
