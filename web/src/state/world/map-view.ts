// 地图视图（P2-S07h world_map.proto）→ 状态层：只搬字段、坐标换成数字毫米、地点种类收窄成字符串；不判发现、不算任何东西。
import { MapSiteKind, type MapView } from "../../gen/shj/v1/world_map_pb";

export type MapSiteKindName = "camp" | "waystone" | "exit" | "respawn";

export interface MapRegionState {
  readonly regionId: string;
  /** 未发现的区域只有 ID（名字、地图、营地都空），界面画“未知”。 */
  readonly discovered: boolean;
  readonly nameKey: string;
  readonly mapIds: readonly string[];
  /** 本人在这个区域已激活的界碑。 */
  readonly campLandmarkIds: readonly string[];
}

/** 当前地图上的地点（界碑只含本人已激活的；出口带目的地图）。 */
export interface MapSiteState {
  readonly kind: MapSiteKindName;
  readonly siteId: string;
  readonly xMm: number;
  readonly yMm: number;
  readonly destMapId: string;
}

/** 本人已激活的界碑（各地图都有）；地图不在本进程时没有坐标。 */
export interface MapWaystoneState {
  readonly landmarkId: string;
  readonly nameKey: string;
  readonly mapId: string;
  readonly regionId: string;
  readonly position: { readonly xMm: number; readonly yMm: number } | null;
}

/** 任务目标的导航点；submit 为真是可交付任务的交付人站位（objectiveId 为空）。 */
export interface MapQuestMarkState {
  readonly questId: string;
  readonly objectiveId: string;
  readonly mapId: string;
  readonly xMm: number;
  readonly yMm: number;
  readonly submit: boolean;
}

export interface MapViewState {
  readonly mapId: string;
  readonly regions: readonly MapRegionState[];
  readonly sites: readonly MapSiteState[];
  readonly waystones: readonly MapWaystoneState[];
  readonly questMarks: readonly MapQuestMarkState[];
}

const SITE_KIND: Readonly<Partial<Record<MapSiteKind, MapSiteKindName>>> = {
  [MapSiteKind.CAMP]: "camp",
  [MapSiteKind.WAYSTONE]: "waystone",
  [MapSiteKind.EXIT]: "exit",
  [MapSiteKind.RESPAWN]: "respawn",
};

/** 没下发为 null；种类未知的地点丢掉（新服务端加了种类，老客户端不画）。 */
export function mapViewOf(v: MapView | undefined): MapViewState | null {
  if (v === undefined) return null;
  const sites = v.sites.flatMap((s): MapSiteState[] => {
    const kind = SITE_KIND[s.kind];
    return kind === undefined ? [] : [{ kind, siteId: s.siteId, xMm: s.position?.xMm ?? 0, yMm: s.position?.yMm ?? 0, destMapId: s.destMapId }];
  });
  return {
    mapId: v.mapId,
    regions: v.regions.map((r) => ({ regionId: r.regionId, discovered: r.discovered, nameKey: r.nameKey, mapIds: [...r.mapIds], campLandmarkIds: [...r.campLandmarkIds] })),
    sites,
    waystones: v.waystones.map((w) => ({ landmarkId: w.landmarkId, nameKey: w.nameKey, mapId: w.mapId, regionId: w.regionId, position: w.position === undefined ? null : { xMm: w.position.xMm, yMm: w.position.yMm } })),
    questMarks: v.questMarks.map((q) => ({ questId: q.questId, objectiveId: q.objectiveId, mapId: q.mapId, xMm: q.position?.xMm ?? 0, yMm: q.position?.yMm ?? 0, submit: q.submit })),
  };
}
