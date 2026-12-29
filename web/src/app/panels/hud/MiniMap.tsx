import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import config from "./hud-config.json";
import type { HudDot, HudGround, HudMapMark, HudMapMarkKind, HudMapShape, HudZone } from "./hud-types";

export type MiniMapVariant = "hud" | "region";

interface MiniMapProps {
  readonly shape: HudMapShape;
  readonly self: { readonly x: number; readonly y: number };
  /** 自身朝向（毫度，0 朝东、逆时针为正）。 */
  readonly facingMdeg: number;
  readonly dots: readonly HudDot[];
  /** 地点标记（营地、界碑、区域出入口、任务目标、复活点），不给时不画。 */
  readonly marks?: readonly HudMapMark[];
  /** 任务交互点（米），淡金色空心圈；不给时不画。 */
  readonly questPoints?: readonly { readonly x: number; readonly y: number }[];
  /** hud：HUD 右上角的小地图（图例悬停浮出）；region：区域地图里放大显示（图例常显）。 */
  readonly variant?: MiniMapVariant;
  /** 手绘区域底图（区域地图用，总指挥 2026-12-29）：给了就垫在最底下、裁到地图范围，不画地表色块。 */
  readonly art?: MiniMapArt | undefined;
  /** 缩放倍数（1 为整张地图大小的取景框）；HUD 小地图始终以自己为中心，区域地图放大时不出地图边界。 */
  readonly zoom?: number;
}

const clamp = (v: number, lo: number, hi: number): number => Math.min(Math.max(v, lo), Math.max(lo, hi));

/**
 * 取景框（SVG 坐标，y 向下）。HUD 小地图始终以自己为中心（圆形外框会遮住四角，贴边取景时站在地图角上就看不见自己），
 * 出了地图的部分露出底色；区域地图整图或放大时不出地图边界。
 */
export function viewBoxOf(w: number, h: number, self: { readonly x: number; readonly y: number }, zoom: number, variant: MiniMapVariant = "region"): string {
  const z = Math.max(1, zoom);
  const base = hudBaseSpan(w, h, variant);
  const vw = base.w / z;
  const vh = base.h / z;
  const x = self.x - vw / 2;
  const y = h - self.y - vh / 2;
  if (variant === "hud") return `${x} ${y} ${vw} ${vh}`;
  if (z === 1) return `0 0 ${w} ${h}`;
  return `${clamp(x, 0, w - vw)} ${clamp(y, 0, h - vh)} ${vw} ${vh}`;
}

/** 底档取景（米）：区域地图与小区域取整张图；HUD 小地图在大区域取以自己为中心的局部正方形（P2-C10）。 */
function hudBaseSpan(w: number, h: number, variant: MiniMapVariant): { readonly w: number; readonly h: number } {
  if (variant !== "hud" || Math.max(w, h) <= config.minimapLocalFromM) return { w, h };
  const side = 2 * config.minimapLocalRadiusM;
  return { w: side, h: side };
}

type Point = readonly [number, number];

const MDEG_PER_DEG = 1000;

/** 世界坐标（y 向北）换成 SVG 坐标（y 向下）。 */
const pts = (points: readonly Point[], height: number): string => points.map(([x, y]) => `${x},${height - y}`).join(" ");

function Zone({ zone, height }: { readonly zone: HudZone; readonly height: number }): ReactElement {
  if (zone.kind === "circle") {
    return <circle className="hud-map__safe" data-zone="safe" cx={zone.x} cy={height - zone.y} r={zone.r} />;
  }
  return <polygon className="hud-map__safe" data-zone="safe" points={pts(zone.points, height)} />;
}

// 地形底图：默认材质铺满，再依次盖区域、路线（与世界地面同一份烘焙数据）。材质颜色在样式里按 data-material 取 tokens。
/** 已加载的区域底图：资源 ID、图片地址、在小地图坐标（米，y 向下）里的位置。 */
export interface MiniMapArt {
  readonly id: string;
  readonly src: string;
  readonly rect: { readonly x: number; readonly y: number; readonly width: number; readonly height: number };
}

const ART_CLIP_ID = "hud-map-art-clip";

/** 底图裁到地图范围（图下方的图例带、四周留边都不露出来）。 */
function RegionArt({ art, width, height }: { readonly art: MiniMapArt; readonly width: number; readonly height: number }): ReactElement {
  const { x, y, width: aw, height: ah } = art.rect;
  return (
    <>
      <defs>
        <clipPath id={ART_CLIP_ID}>
          <rect x={0} y={0} width={width} height={height} />
        </clipPath>
      </defs>
      <image className="hud-map__art" data-asset-id={art.id} href={art.src} x={x} y={y} width={aw} height={ah} preserveAspectRatio="none" clipPath={`url(#${ART_CLIP_ID})`} />
    </>
  );
}

function Ground({ ground, width, height }: { readonly ground: HudGround; readonly width: number; readonly height: number }): ReactElement {
  // 路线在整图缩略里太细会看不见：宽度不小于长边的 pathMinRatio。
  const minPath = Math.max(width, height) * config.pathMinRatio;
  return (
    <g className="hud-map__terrain">
      <rect className="hud-map__ground" data-ground="default" data-material={ground.defaultMaterial} x={0} y={0} width={width} height={height} />
      {ground.areas.map((a, i) => (
        <polygon key={`a${i}`} className="hud-map__area" data-ground="area" data-material={a.material} points={pts(a.points, height)} />
      ))}
      {ground.paths.map((p, i) => (
        <polyline key={`p${i}`} className="hud-map__path" data-ground="path" data-material={p.material} points={pts(p.points, height)} strokeWidth={Math.max(p.width, minPath)} />
      ))}
    </g>
  );
}

// 标记形状各异：自己是带朝向的箭头，其他玩家是方块，怪物是菱形（颜色之外还有形状）。
function Dot({ dot, height, size }: { readonly dot: HudDot; readonly height: number; readonly size: number }): ReactElement {
  const at = `translate(${dot.x} ${height - dot.y})`;
  if (dot.kind === "player") {
    return <rect className="hud-map__player" data-mark="player" transform={at} x={-size / 2} y={-size / 2} width={size} height={size} />;
  }
  const r = size * 0.75;
  return <polygon className="hud-map__monster" data-mark="monster" transform={at} points={`0,${-r} ${r},0 0,${r} ${-r},0`} />;
}

/** 地点标记的单位形状（半径 1，屏幕坐标 y 向下）：营地圆、界碑碑形、出口三角、任务五角星、复活点六边形。 */
const MARK_SHAPES: Readonly<Record<Exclude<HudMapMarkKind, "camp">, readonly Point[]>> = {
  waystone: [[-0.75, 1], [-0.75, 0.72], [-0.5, 0.72], [-0.5, -0.5], [0, -1.05], [0.5, -0.5], [0.5, 0.72], [0.75, 0.72], [0.75, 1]],
  exit: [[0, -1], [1, 0.8], [-1, 0.8]],
  quest: [[0, -1], [0.24, -0.32], [0.95, -0.31], [0.38, 0.12], [0.59, 0.81], [0, 0.4], [-0.59, 0.81], [-0.38, 0.12], [-0.95, -0.31], [-0.24, -0.32]],
  respawn: [[-0.5, -0.87], [0.5, -0.87], [1, 0], [0.5, 0.87], [-0.5, 0.87], [-1, 0]],
};

const scaled = (shape: readonly Point[], r: number): string => shape.map(([x, y]) => `${x * r},${y * r}`).join(" ");

// 地点标记：形状与颜色都各不相同（颜色之外还有形状），描深色边，压在地表上也看得清。
function Mark({ mark, height, size }: { readonly mark: HudMapMark; readonly height: number; readonly size: number }): ReactElement {
  const at = `translate(${mark.x} ${height - mark.y})`;
  const r = size * 0.8;
  if (mark.kind === "camp") return <circle className="hud-map__camp" data-mark="camp" transform={at} cx={0} cy={0} r={r * 0.7} />;
  return <polygon className={`hud-map__${mark.kind}`} data-mark={mark.kind} transform={at} points={scaled(MARK_SHAPES[mark.kind], r)} />;
}

/** 任务交互点的圆圈半径相对标记大小（总指挥 2026-12-26：淡金色空心圈，与世界里的光圈对应）。 */
const QUEST_POINT_SCALE = 0.7;

// 地点名：贴在标记旁，往 labelSide 写（左右，或挤的时候写到上下；map-model 用同一套字号与间距判断会不会压到别的标记）。
// 不给方向时按左半边向右写、右半边向左写；深色描边压在地表上也看得清。
function MarkLabel({ mark, label, width, height, size }: { readonly mark: HudMapMark; readonly label: string; readonly width: number; readonly height: number; readonly size: number }): ReactElement {
  const side = mark.labelSide ?? (mark.x < width / 2 ? "right" : "left");
  const gap = size * config.markLabelGap;
  const fontSize = size * config.markLabelScale;
  const y = height - mark.y;
  const at =
    side === "right" ? { x: mark.x + gap, y, anchor: "start", base: "middle" }
    : side === "left" ? { x: mark.x - gap, y, anchor: "end", base: "middle" }
    : side === "above" ? { x: mark.x, y: y - gap * 0.8, anchor: "middle", base: "text-after-edge" }
    : { x: mark.x, y: y + gap * 0.8, anchor: "middle", base: "text-before-edge" };
  return (
    <text className="hud-map__label" data-mark-label={mark.kind} data-side={side} x={at.x} y={at.y} fontSize={fontSize} textAnchor={at.anchor} dominantBaseline={at.base}>
      {label}
    </text>
  );
}

/** 朝东的箭头（本地坐标），整体按朝向旋转。 */
function arrowPoints(r: number): string {
  return `${r},0 ${-r * 0.7},${r * 0.65} ${-r * 0.35},0 ${-r * 0.7},${-r * 0.65}`;
}

const LEGEND = [
  { key: "camp", row: "area" },
  { key: "spawn", row: "area" },
  { key: "monster", row: "mark" },
  { key: "player", row: "mark" },
  { key: "self", row: "mark" },
] as const;

/** 地点一行：只列地图上实际有的（营地的图例在区域一行）。 */
const SITE_LEGEND = ["waystone", "exit", "quest", "respawn"] as const;

// 图例：样式与地图上的标记同一套（营地虚线圈、刷怪带半透明圆、怪物菱形、玩家方块、自己箭头；地点一行按地图上有的列出）。
// HUD 小地图的图例悬停时才浮出，不占小地图高度；区域地图常显，且不列“怪物、玩家”（区域地图不画实时实体点）。P2-C10 总指挥裁决。
type LegendKey = (typeof LEGEND)[number]["key"] | (typeof SITE_LEGEND)[number];
const LIVE_KEYS: readonly LegendKey[] = ["monster", "player"];

/** 图例的行：HUD 小地图分“区域、实体、地点”三行；区域地图常显、空间宽，合成一行自动换行，并去掉实时实体两项。 */
function legendRows(marks: readonly HudMapMark[], variant: MiniMapVariant): readonly (readonly LegendKey[])[] {
  const sites = SITE_LEGEND.filter((k) => marks.some((m) => m.kind === k));
  if (variant === "region") return [[...LEGEND.map((l): LegendKey => l.key).filter((k) => !LIVE_KEYS.includes(k)), ...sites]];
  const rows = (["area", "mark"] as const).map((row) => LEGEND.filter((l) => l.row === row).map((l) => l.key));
  return sites.length === 0 ? rows : [...rows, sites];
}

function Legend({ marks, variant }: { readonly marks: readonly HudMapMark[]; readonly variant: MiniMapVariant }): ReactElement {
  return (
    <div className="hud-map__legend" data-testid="hud-minimap-legend" data-mode={variant === "region" ? "always" : "hover"} aria-hidden="true">
      {legendRows(marks, variant).map((row) => (
        <span key={row.join()} className="hud-map__legend-row">
          {row.map((key) => (
            <span key={key} className="hud-map__legend-item" data-legend={key}>
              {th(`loc.ui.hud.minimap.legend.${key}`)}
            </span>
          ))}
        </span>
      ))}
    </div>
  );
}

// 小地图：整张地图缩在一个方框里。地形底图、阻挡轮廓、营地与刷怪带、地点标记（营地、界碑、出口、任务目标）、视野内的实体点、自己的朝向箭头，底部图例。
// 区域地图（UI-MAP-002）也用它，放大显示。
/** 标记的上下层（巡检 2026-12-29，总指挥裁定 4）：营地在最下，复活点最上；自己的箭头另画在所有标记之后。 */
const MARK_LAYER: Readonly<Record<HudMapMark["kind"], number>> = { camp: 0, waystone: 1, quest: 2, exit: 3, respawn: 4 };
const layered = (marks: readonly HudMapMark[]): readonly HudMapMark[] => [...marks].sort((a, b) => MARK_LAYER[a.kind] - MARK_LAYER[b.kind]);

/** 区域地图上垫在自己箭头下的深色光晕半径（相对箭头长度）。 */
const SELF_HALO_SCALE = 0.75;

export function MiniMap({ shape, self, facingMdeg, dots, marks = [], questPoints = [], variant = "hud", zoom = 1, art }: MiniMapProps): ReactElement {
  const { widthM: w, heightM: h } = shape;
  // 标记按取景框大小定，放大后屏幕上的标记大小不变。
  const base = hudBaseSpan(w, h, variant);
  const long = Math.max(base.w, base.h) / Math.max(1, zoom);
  const size = long * config.markRatio;
  const arrowLen = long * config.arrowRatio;
  const deg = -facingMdeg / MDEG_PER_DEG;
  const drawn = layered(marks);
  return (
    <div className="hud-map-wrap">
      <svg className="hud-map" data-testid="hud-minimap" role="img" aria-label={th("loc.ui.hud.minimap.label")} data-zoom={zoom} data-art={art === undefined ? "none" : "ready"} viewBox={viewBoxOf(w, h, self, zoom, variant)} preserveAspectRatio={variant === "hud" ? "xMidYMid slice" : "xMidYMid meet"}>
        {art === undefined ? <Ground ground={shape.ground} width={w} height={h} /> : <RegionArt art={art} width={w} height={h} />}
        {shape.blockers.map((b, i) => (
          <polygon key={`b${i}`} className="hud-map__blocker" data-zone="blocker" points={pts(b, h)} />
        ))}
        {shape.safeZones.map((zone, i) => (
          <Zone key={i} zone={zone} height={h} />
        ))}
        {shape.spawnAreas.map((a, i) => (
          <circle key={`spawn-${i}`} className="hud-map__spawn" data-zone="spawn" cx={a.x} cy={h - a.y} r={a.r} />
        ))}
        {drawn.map((mark, i) => (
          <Mark key={`m${i}`} mark={mark} height={h} size={size} />
        ))}
        {variant === "region"
          ? marks.map((mark, i) => (mark.label === undefined ? null : <MarkLabel key={`l${i}`} mark={mark} label={mark.label} width={w} height={h} size={size} />))
          : null}
        {questPoints.map((p, i) => (
          <circle key={`q${i}`} className="hud-map__quest-point" data-mark="quest-point" cx={p.x} cy={h - p.y} r={size * QUEST_POINT_SCALE} />
        ))}
        {dots.map((dot, i) => (
          <Dot key={i} dot={dot} height={h} size={size} />
        ))}
        <g className="hud-map__self" data-mark="self" transform={`translate(${self.x} ${h - self.y}) rotate(${deg === 0 ? 0 : deg})`}>
          {variant === "region" ? <circle className="hud-map__self-halo" cx={0} cy={0} r={arrowLen * SELF_HALO_SCALE} /> : null}
          <polygon className="hud-map__arrow" data-mark="arrow" points={arrowPoints(arrowLen)} />
        </g>
      </svg>
      <Legend marks={marks} variant={variant} />
    </div>
  );
}
