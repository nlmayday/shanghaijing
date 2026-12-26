// 烘焙产物里客户端用到的部分。全是整数毫米。
export type Edge = readonly [x1: number, y1: number, x2: number, y2: number];

export interface BakedBlocker {
  readonly id: string;
  readonly minX: number;
  readonly minY: number;
  readonly maxX: number;
  readonly maxY: number;
  /** 逆时针，多边形内部在每条边左侧。 */
  readonly edges: readonly Edge[];
}

/** 烘焙产物里的区域形状（整数毫米）：圆或逆时针多边形。 */
export type BakedShape =
  | { readonly kind: "circle"; readonly xMm: number; readonly yMm: number; readonly radiusMm: number }
  | { readonly kind: "polygon"; readonly pointsMm: readonly (readonly [number, number])[] };

export interface BakedArea {
  readonly id: string;
  readonly shape: BakedShape;
}

/** 刷怪圆；devOnly 是只在 dev/test 加载的开发练功点（地图源 dev_only）。 */
export interface BakedSpawnCircle extends BakedArea {
  readonly devOnly: boolean;
}

export interface BakedCameraZone extends BakedArea {
  readonly zoom: number;
}

export interface BakedSpawnPoint {
  readonly id: string;
  readonly xMm: number;
  readonly yMm: number;
}

/** 地图上的标记点（区域出口 GATE、精英、首领、撤离点、地标等）；enabled 为 false 表示本阶段只标位置。 */
export interface BakedMarker {
  readonly id: string;
  readonly type: string;
  readonly xMm: number;
  readonly yMm: number;
  /** 标记半径（毫米，烘焙键 radius_mm）；没写为 0。 */
  readonly radiusMm: number;
  readonly enabled: boolean;
  /** 地标等标记的美术资源 ID（烘焙键 art_id）；没有美术为 null。 */
  readonly artId: string | null;
}

/** 摆件（烘焙顶层 props，data/maps/README.md §2.6）：已展开，每件一条；不阻挡、不可选中，只影响画面。 */
export interface BakedProp {
  /** 单件为源 id；成串摆件为 <源 id>#<序号>。 */
  readonly id: string;
  readonly artId: string;
  /** 脚底锚点（毫米）。 */
  readonly xMm: number;
  readonly yMm: number;
  /** 图片水平镜像。 */
  readonly mirror: boolean;
}

/** 复活点；名称文案键可选。 */
export interface BakedRespawnPoint {
  readonly id: string;
  readonly xMm: number;
  readonly yMm: number;
  readonly nameKey: string | null;
}

export type PointMm = readonly [x: number, y: number];

/** 地表材质（grass、dirt、stone、shallow_water 等；客户端不认识的按默认材质画）。只用于画面。 */
export interface BakedGroundArea {
  readonly material: string;
  /** 逆时针多边形。 */
  readonly pointsMm: readonly PointMm[];
}

export interface BakedGroundPath {
  readonly material: string;
  readonly pointsMm: readonly PointMm[];
  /** 整条带宽。 */
  readonly widthMm: number;
}

/** 地表材质层（P1-C20）：defaultMaterial 铺满，再依次盖 areas、paths。 */
export interface BakedGround {
  readonly defaultMaterial: string;
  readonly areas: readonly BakedGroundArea[];
  readonly paths: readonly BakedGroundPath[];
}

export interface BakedMap {
  readonly mapId: string;
  readonly navmeshVersion: number;
  readonly contentHash: string;
  readonly widthMm: number;
  readonly heightMm: number;
  readonly cellMm: number;
  readonly cols: number;
  readonly rows: number;
  /** 自南向北，每行一个字符串；"." 可走，"#" 不可走。只用来寻路，不用来判定站立。 */
  readonly walkable: readonly string[];
  readonly blockers: readonly BakedBlocker[];
  /** 地图默认的场景镜头系数（原样小数，没写为 1）。 */
  readonly cameraZoom: number;
  readonly cameraZones: readonly BakedCameraZone[];
  readonly safeZones: readonly BakedArea[];
  /** 只含启用的刷怪圈。 */
  readonly spawnCircles: readonly BakedSpawnCircle[];
  readonly spawnPoints: readonly BakedSpawnPoint[];
  /** 地点标记（P2-C10 区域地图取区域出口）；没有为空。 */
  readonly markers: readonly BakedMarker[];
  /** 摆件；地图没有摆件为空。 */
  readonly props: readonly BakedProp[];
  readonly respawnPoints: readonly BakedRespawnPoint[];
  readonly ground: BakedGround;
}
