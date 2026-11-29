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
}
