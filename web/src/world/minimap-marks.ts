// HUD 小地图的地点（P2-C10 接 S07h）：有本图的服务端地图视图就按视图画，视图没到（或还是上一张图的）按烘焙数据。
// 视图每份完整、整体替换（引用变了才是新的）；视野里的界碑按内容比较（实体表每个 tick 都可能换）。
import { minimapMarksOf } from "../app/panels/map/bake-map-view";
import { minimapMarksFromView, seenWaystonesOf, type SeenWaystone } from "../app/panels/map/server-map-view";
import type { HudMapMark } from "../app/panels/hud/hud-types";
import type { WorldState } from "../state/world/types";
import { baseMapId } from "./load-bake";
import type { BakedMap } from "./predict/bake-types";

export function minimapMarksFor(state: Pick<WorldState, "mapView" | "entities">, bake: BakedMap): readonly HudMapMark[] {
  const view = state.mapView;
  if (view === null || baseMapId(view.mapId) !== bake.mapId) return minimapMarksOf(bake);
  return minimapMarksFromView(view, bake, seenWaystonesOf(state.entities));
}

const sameSeen = (a: readonly SeenWaystone[], b: readonly SeenWaystone[]): boolean =>
  a.length === b.length && a.every((w, i) => { const o = b[i]; return o !== undefined && o.landmarkId === w.landmarkId && o.active === w.active && o.xMm === w.xMm && o.yMm === w.yMm; });

interface MarksStore {
  get(): Pick<WorldState, "mapView" | "entities">;
  subscribe(listener: () => void): () => void;
}

/** 视图或视野界碑变了才重算并通知；返回退订。 */
export function watchMinimapMarks(store: MarksStore, bake: () => BakedMap, onMarks: (marks: readonly HudMapMark[]) => void): () => void {
  let lastView = store.get().mapView;
  let lastSeen = seenWaystonesOf(store.get().entities);
  return store.subscribe(() => {
    const s = store.get();
    const seen = seenWaystonesOf(s.entities);
    if (s.mapView === lastView && sameSeen(seen, lastSeen)) return;
    lastView = s.mapView;
    lastSeen = seen;
    onMarks(minimapMarksFor(s, bake()));
  });
}
