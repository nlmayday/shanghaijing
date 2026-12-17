// 阻挡的画法按地图图集选（town01 2026-12-17）：野外岩台，山海城坊院矮石台。纯计算，不碰 PixiJS。
import config from "../render-config.json";
import type { AtlasSpec } from "./atlas-layout";

export interface BlockerStyle {
  /** 顶面贴图的材质键，按顺序取第一个图集里有的。 */
  readonly top: readonly string[];
  /** 台高（米）。 */
  readonly heightM: number;
  /** 侧面贴崖面图；false 时画两色侧面。 */
  readonly cliffs: boolean;
  /** 顶面铺崖顶草地。 */
  readonly plateau: boolean;
}

const WILD: BlockerStyle = { top: ["rock", "stone"], heightM: config.blockers.heightM, cliffs: true, plateau: true };

export function blockerStyleOf(atlas: AtlasSpec): BlockerStyle {
  return atlas.blocker === undefined ? WILD : { ...atlas.blocker, top: [...atlas.blocker.top] };
}

/** 摆件占地阻挡的 ID 前缀（后端把摆件占地并进烘焙 blockers）：摆件自己的图就是它，不另画台。 */
const PROP_PREFIX = "prop:";

/** 这块阻挡画不画成台：摆件占地任何地图都不画；图集给了 hideIdPrefixes 的（山海城城墙、补墙，墙由墙件摆件画）不画。 */
export function blockerDrawn(id: string, atlas: AtlasSpec): boolean {
  if (id.startsWith(PROP_PREFIX)) return false;
  return !(atlas.blocker?.hideIdPrefixes ?? []).some((p) => id.startsWith(p));
}
