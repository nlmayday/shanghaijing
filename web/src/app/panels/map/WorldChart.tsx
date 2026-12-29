// 世界地图水墨示意图（界面改造第五步，总指挥 2026-12-25 方案 3）：CSS/SVG 画节点、驿路与地名。
// 节点方位按命名圣经，连线按传送门；当前所在的图写名字并加金圈，未发现的图画成云雾、只写“未知区域”。
// 世界总览底图 ENV_WORLD_OVERVIEW_ART_V001（E 线 2026-12-29）按资源清单懒加载（WebP，不进脚本包），覆盖整个取景，
// 垫在 .map-chart__ground 下面；图到了 ground 改成一层淡墨（data-art=ready），图没到时 ground 照旧是 CSS 底。
import type { ReactElement } from "react";
import { rid } from "../../../assets/manifest";
import { useImageAsset } from "../../../assets/react";
import { mapText, tm } from "../../../i18n/map";
import type { WorldChart, WorldChartEdge, WorldChartNode } from "./world-chart";

const NODE_R = 5;
/** 取景：只取节点所在的一带（y 约 30–85），不留大片空白；以后有底图再按底图定。 */
const VIEW = { x: 0, y: 24, w: 100, h: 70 } as const;
const CHART_VIEW = `${VIEW.x} ${VIEW.y} ${VIEW.w} ${VIEW.h}`;
/** 底图覆盖的正好是取景（美术交付：像素 = (20x, 20(y−24))）。 */
const OVERVIEW_ART = rid("ENV_WORLD_OVERVIEW_ART_V001");
/** 字号（示意图坐标 0–100）：地名、当前所在的地名、指北针。 */
const FONT = { name: 3.6, current: 4.4, compass: 3 } as const;
/** 连线略向外弯（弦长的比例），像驿路而不是直尺线。 */
const BEND = 0.12;

function Edge({ edge, nodes }: { readonly edge: WorldChartEdge; readonly nodes: ReadonlyMap<string, WorldChartNode> }): ReactElement | null {
  const a = nodes.get(edge.a);
  const b = nodes.get(edge.b);
  if (a === undefined || b === undefined) return null;
  const mx = (a.x + b.x) / 2 - (b.y - a.y) * BEND;
  const my = (a.y + b.y) / 2 + (b.x - a.x) * BEND;
  return <path className="map-chart__road" data-chart-edge={`${edge.a}-${edge.b}`} d={`M ${a.x} ${a.y} Q ${mx} ${my} ${b.x} ${b.y}`} />;
}

function Node({ node }: { readonly node: WorldChartNode }): ReactElement {
  const name = node.known ? mapText(`loc.world.map.${node.mapId}`) : tm("loc.ui.map.world.unknown");
  return (
    <g className="map-chart__node" data-chart-node={node.mapId} data-known={node.known} data-current={node.current} transform={`translate(${node.x} ${node.y})`}>
      {node.known ? (
        <>
          {node.current ? <circle className="map-chart__halo" r={NODE_R * 1.7} /> : null}
          <circle className="map-chart__seal" r={NODE_R} />
        </>
      ) : (
        <g className="map-chart__cloud" aria-hidden="true">
          <ellipse cx={-3} cy={0.5} rx={5} ry={3.2} />
          <ellipse cx={2.5} cy={-1} rx={5.5} ry={3.8} />
          <ellipse cx={1} cy={2} rx={6} ry={2.8} />
        </g>
      )}
      <text className="map-chart__name" y={NODE_R + 5} fontSize={node.current ? FONT.current : FONT.name} textAnchor="middle">
        {name}
      </text>
    </g>
  );
}

export function WorldChartView({ chart }: { readonly chart: WorldChart }): ReactElement {
  const nodes = new Map(chart.nodes.map((n) => [n.mapId, n]));
  const art = useImageAsset(OVERVIEW_ART);
  const artSrc = art.status === "ready" && !art.placeholder ? art.value.src : null;
  return (
    <div className="map-chart">
      <svg className="map-chart__svg" data-testid="world-chart" role="img" aria-label={tm("loc.ui.map.world.chart")} viewBox={CHART_VIEW} preserveAspectRatio="xMidYMid meet">
        {artSrc === null ? null : (
          <image className="map-chart__art" data-asset-id={OVERVIEW_ART} href={artSrc} x={VIEW.x} y={VIEW.y} width={VIEW.w} height={VIEW.h} preserveAspectRatio="none" />
        )}
        <rect className="map-chart__ground" data-art={artSrc === null ? "none" : "ready"} x={0} y={0} width={100} height={100} />
        <g className="map-chart__compass" aria-hidden="true" transform="translate(93 34)">
          <path d="M 0 -5 L 1.6 0 L 0 -1.2 L -1.6 0 Z" />
          <text y={-6.5} fontSize={FONT.compass} textAnchor="middle">
            {tm("loc.ui.map.world.north")}
          </text>
        </g>
        {chart.edges.map((e) => (
          <Edge key={`${e.a}-${e.b}`} edge={e} nodes={nodes} />
        ))}
        {chart.nodes.map((n) => (
          <Node key={n.mapId} node={n} />
        ))}
      </svg>
    </div>
  );
}
