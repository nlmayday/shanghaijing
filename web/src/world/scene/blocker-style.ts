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
