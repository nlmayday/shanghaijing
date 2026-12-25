// 世界地图水墨示意图的数据（总指挥 2026-12-25 方案 3）：节点位置取 world-layout.json（方位按命名圣经），
// 连线取传送门显示表（= portals.yaml，测试核对）。已知＝当前所在加服务端下发的已发现地图（f84e2ace），其余画云雾。
import gates from "./gate-destinations.json";
import layout from "./world-layout.json";

export interface WorldChartNode {
  readonly mapId: string;
  /** 0–100，x 向东、y 向南。 */
  readonly x: number;
  readonly y: number;
  readonly current: boolean;
  readonly known: boolean;
}

export interface WorldChartEdge {
  readonly a: string;
  readonly b: string;
}

export interface WorldChart {
  readonly nodes: readonly WorldChartNode[];
  readonly edges: readonly WorldChartEdge[];
}

const POSITIONS: Readonly<Record<string, { readonly x: number; readonly y: number }>> = layout.nodes;

/** 传送门两头去重成无向边；位置表里没有的图不画。 */
function edgesOf(): readonly WorldChartEdge[] {
  const seen = new Map<string, WorldChartEdge>();
  for (const { from, to } of Object.values(gates)) {
    if (POSITIONS[from] === undefined || POSITIONS[to] === undefined) continue;
    const [a, b] = [from, to].sort() as [string, string];
    seen.set(`${a}|${b}`, { a, b });
  }
  return [...seen.values()];
}

export function worldChartOf(currentMapId: string, discoveredMapIds: readonly string[] = []): WorldChart {
  const known = new Set([currentMapId, ...discoveredMapIds]);
  const nodes = Object.entries(POSITIONS).map(([mapId, p]): WorldChartNode => ({ mapId, x: p.x, y: p.y, current: mapId === currentMapId, known: known.has(mapId) }));
  return { nodes, edges: edgesOf() };
}
