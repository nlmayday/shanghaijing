import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import config from "./hud-config.json";
import type { HudDot, HudMapShape, HudZone } from "./hud-types";

interface MiniMapProps {
  readonly shape: HudMapShape;
  readonly self: { readonly x: number; readonly y: number };
  readonly dots: readonly HudDot[];
}

function Zone({ zone, height }: { readonly zone: HudZone; readonly height: number }): ReactElement {
  if (zone.kind === "circle") {
    return <circle className="hud-map__safe" data-zone="safe" cx={zone.x} cy={height - zone.y} r={zone.r} />;
  }
  return <polygon className="hud-map__safe" data-zone="safe" points={zone.points.map(([x, y]) => `${x},${height - y}`).join(" ")} />;
}

// 标记形状各异：自己是带圈的圆，其他玩家是方块，怪物是菱形（颜色之外还有形状）。
function Dot({ dot, height, size }: { readonly dot: HudDot; readonly height: number; readonly size: number }): ReactElement {
  const at = `translate(${dot.x} ${height - dot.y})`;
  if (dot.kind === "player") {
    return <rect className="hud-map__player" data-mark="player" transform={at} x={-size / 2} y={-size / 2} width={size} height={size} />;
  }
  const r = size * 0.75;
  return <polygon className="hud-map__monster" data-mark="monster" transform={at} points={`0,${-r} ${r},0 0,${r} ${-r},0`} />;
}

// 小地图雏形：整张地图缩在一个方框里，只有安全区轮廓、自己和视野内的实体点。
export function MiniMap({ shape, self, dots }: MiniMapProps): ReactElement {
  const { widthM: w, heightM: h } = shape;
  const long = Math.max(w, h);
  const size = long * config.markRatio;
  const selfR = long * config.markSelfRatio;
  return (
    <svg className="hud-map" data-testid="hud-minimap" role="img" aria-label={th("loc.ui.hud.minimap.label")} viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="xMidYMid meet">
      <rect className="hud-map__ground" x={0} y={0} width={w} height={h} />
      {shape.safeZones.map((zone, i) => (
        <Zone key={i} zone={zone} height={h} />
      ))}
      {shape.spawnAreas.map((a, i) => (
        <circle key={`spawn-${i}`} className="hud-map__spawn" data-zone="spawn" cx={a.x} cy={h - a.y} r={a.r} />
      ))}
      {dots.map((dot, i) => (
        <Dot key={i} dot={dot} height={h} size={size} />
      ))}
      <g className="hud-map__self" data-mark="self" transform={`translate(${self.x} ${h - self.y})`}>
        <circle r={selfR} />
        <circle className="hud-map__self-core" r={selfR * 0.4} />
      </g>
    </svg>
  );
}
