// 场景里会排序的东西：地标与单位。每帧按脚底位置排序；被地标挡住的角色显示半透明轮廓。
import type { Container } from "pixi.js";
import type { AssetLoader } from "../../assets/loader";
import { rid, type ResourceId } from "../../assets/manifest";
import type { WhiteboxMap } from "../map";
import type { NavGrid } from "../movement/navgrid";
import { scatterUnits } from "../population";
import { worldToScreen } from "../projection";
import { needsOutline, sortByFoot, type Footprint, type Sortable } from "../sorting";
import type { LoadedSprite } from "../sprites/sprite-loader";
import { createActor, type Actor } from "./actor";
import type { Palette } from "./palette";
import { drawLandmark, LANDMARK_HALF_M } from "./whitebox";

/** 角色分层（Flare 男性占位），从下往上画。 */
export const PLAYER_LAYERS: readonly ResourceId[] = [
  "CHR_FLAREMALE_DEFAULTFEET_SPRITE_V001",
  "CHR_FLAREMALE_DEFAULTLEGS_SPRITE_V001",
  "CHR_FLAREMALE_CLOTHPANTS_SPRITE_V001",
  "CHR_FLAREMALE_DEFAULTCHEST_SPRITE_V001",
  "CHR_FLAREMALE_CLOTHSHIRT_SPRITE_V001",
  "CHR_FLAREMALE_DEFAULTHANDS_SPRITE_V001",
  "CHR_FLAREMALE_HEADSHORT_SPRITE_V001",
  "CHR_FLAREMALE_LONGSWORD_SPRITE_V001",
].map(rid);

/** 静止单位轮流用的怪物占位精灵。 */
export const MONSTER_SPRITES: readonly ResourceId[] = [
  "MON_FLAREGOBLIN_DEFAULT_SPRITE_V001",
  "MON_FLARESKELETON_DEFAULT_SPRITE_V001",
  "MON_FLAREZOMBIE_DEFAULT_SPRITE_V001",
  "MON_FLAREANTLION_DEFAULT_SPRITE_V001",
  "MON_FLAREMINOTAUR_DEFAULT_SPRITE_V001",
  "MON_FLAREFIREANT_DEFAULT_SPRITE_V001",
].map(rid);

const UNIT_SEED = 20261128;
const IDLE_PHASE_MS = 997;

interface Entry extends Sortable {
  x: number;
  y: number;
  readonly node: Container;
  readonly actor?: Actor;
}

export interface Entities {
  readonly player: Actor;
  movePlayer(x: number, y: number, screenDir: { x: number; y: number } | null, timeMs: number): void;
  setUnitCount(n: number): void;
  unitCount(): number;
  frame(timeMs: number): void;
}

interface EntityDeps {
  readonly map: WhiteboxMap;
  readonly nav: NavGrid;
  readonly sortLayer: Container;
  readonly overlay: Container;
  readonly loader: AssetLoader<LoadedSprite>;
  readonly palette: Palette;
}

const place = (node: Container, x: number, y: number): void => {
  const p = worldToScreen({ x, y });
  node.position.set(p.sx, p.sy);
};

export function createEntities(deps: EntityDeps): Entities {
  const { map, sortLayer, overlay, loader, palette } = deps;
  const landmarks: Footprint[] = map.landmarks.map((lm) => ({
    x: lm.x,
    y: lm.y,
    halfWidthPx: worldToScreen({ x: LANDMARK_HALF_M, y: -LANDMARK_HALF_M }).sx,
    heightPx: -worldToScreen({ x: 0, y: 0, z: lm.heightM }).sy,
  }));
  const entries: Entry[] = map.landmarks.map((lm) => {
    const node = drawLandmark(lm.heightM, palette);
    place(node, lm.x, lm.y);
    sortLayer.addChild(node);
    return { id: `lm-${lm.id}`, x: lm.x, y: lm.y, node };
  });
  const player = createActor("self", PLAYER_LAYERS, loader, palette);
  const self: Entry = { id: "self", x: map.spawn.x, y: map.spawn.y, node: player.node, actor: player };
  entries.push(self);
  sortLayer.addChild(player.node);
  overlay.addChild(player.ghost);
  let statics: Entry[] = [];

  const setUnitCount = (n: number): void => {
    statics.forEach((e) => {
      sortLayer.removeChild(e.node);
      e.node.destroy({ children: true });
    });
    statics = scatterUnits(map, deps.nav, n, UNIT_SEED).map((u) => {
      const actor = createActor(u.id, [MONSTER_SPRITES[u.variant % MONSTER_SPRITES.length] as ResourceId], loader, palette);
      place(actor.node, u.x, u.y);
      sortLayer.addChild(actor.node);
      return { id: u.id, x: u.x, y: u.y, node: actor.node, actor };
    });
  };

  return {
    player,
    movePlayer(x, y, screenDir, timeMs) {
      self.x = x;
      self.y = y;
      place(player.node, x, y);
      place(player.ghost, x, y);
      player.pose(timeMs, screenDir);
      player.ghost.visible = needsOutline({ x, y, halfWidthPx: player.halfWidthPx, heightPx: player.heightPx }, landmarks);
    },
    setUnitCount,
    unitCount: () => statics.length + 1,
    frame(timeMs) {
      statics.forEach((e, i) => e.actor?.pose(timeMs + i * IDLE_PHASE_MS, null));
      sortByFoot([...entries, ...statics]).forEach((e, i) => {
        e.node.zIndex = i;
      });
    },
  };
}
