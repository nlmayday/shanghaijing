import type { ReactElement, ReactNode } from "react";
import { th } from "../../i18n/hud";
import { Icon } from "../../ui";
import { floatersOf } from "../../world/scene/damage-floaters";
import { aimGeometry, type AimGeometry } from "../../world/scene/aim-geometry";
import { hatchSegments } from "../../world/scene/hatch";
import { telegraphStyle } from "../../world/scene/telegraph-style";
import { worldToScreen } from "../../world/projection";
import config from "../../world/render-config.json";
import { StatusCategory } from "../../gen/shj/v1/world_combat_pb";
import { StatusIcons } from "../panels/hud/StatusIcons";
import type { HudStatus } from "../panels/hud/hud-types";
import type { SampleState } from "./gallery-samples";

// UI-HUD-005 预警、伤害数字与效果图标样张。预警用同一套几何与斜纹函数画成内联 SVG（颜色取 tokens），
// 不连世界；世界里的真实绘制在 world/scene/telegraph-layer.ts。

const ORIGIN = { x: 0, y: 0 };
const EAST = { x: 1, y: 0 };
const HOSTILE: AimGeometry = aimGeometry({ kind: "sector", radiusM: 6, angleDeg: 120 }, ORIGIN, EAST, null)!;
const OWN: AimGeometry = aimGeometry({ kind: "circle", radiusM: 3 }, ORIGIN, EAST, { x: 9, y: -4 })!;

const STATUSES: readonly HudStatus[] = [
  { statusId: "slow", stacks: 1, harmful: true, category: StatusCategory.SLOW },
  { statusId: "poison_dot", stacks: 2, harmful: true, category: StatusCategory.DOT, timer: { remainingS: 4, fraction: 0.4 } },
  { statusId: "mark", stacks: 1, harmful: true, category: StatusCategory.MARK, timer: { remainingS: 9, fraction: 0.75 } },
  { statusId: "shield", stacks: 1, category: StatusCategory.SHIELD, timer: { remainingS: 6, fraction: 0.6 } },
  { statusId: "buff_stat", stacks: 1, category: StatusCategory.BUFF_STAT },
  { statusId: "sword_qi", stacks: 3, category: StatusCategory.SCHOOL_RESOURCE },
];

const renderIcon = (id: Parameters<typeof Icon>[0]["id"], label: string, fallback?: ReactNode): ReactElement => <Icon id={id} label={label} fallback={fallback} />;

function Shape({ geometry, hostile, low }: { readonly geometry: AimGeometry; readonly hostile: boolean; readonly low: boolean }): ReactNode {
  const style = telegraphStyle(low ? "low" : "high", hostile, 1);
  const pts = geometry.points.map((p) => worldToScreen(p));
  const d = `${pts.map((p, i) => `${i === 0 ? "M" : "L"}${p.sx} ${p.sy}`).join(" ")} Z`;
  const tone = hostile ? "hostile" : "own";
  return (
    <g className={`fx-shape fx-shape--${tone}`}>
      <path className="fx-shape__fill" d={d} style={{ fillOpacity: style.fillAlpha }} />
      {style.hatch
        ? hatchSegments(pts, config.telegraph.hatchSpacingPx).map((s) => (
            <line key={`${s.a.sx}:${s.a.sy}`} className="fx-shape__hatch" x1={s.a.sx} y1={s.a.sy} x2={s.b.sx} y2={s.b.sy} />
          ))
        : null}
      <path className="fx-shape__line" d={d} />
    </g>
  );
}

function Telegraphs({ low }: { readonly low: boolean }): ReactNode {
  return (
    <svg className="fx-svg" viewBox="-100 -170 680 240" role="img" aria-label={th("loc.ui.hud.fx.shapes")}>
      <Shape geometry={HOSTILE} hostile low={low} />
      <Shape geometry={OWN} hostile={false} low={low} />
    </svg>
  );
}

function Numbers(): ReactNode {
  const self = 1n;
  const rows = [
    floatersOf({ targetId: 9n, critical: false, damageType: "DIRECT", shieldAbsorbed: 0n, hpDamage: 1280n }, self),
    floatersOf({ targetId: 9n, critical: true, damageType: "DIRECT", shieldAbsorbed: 0n, hpDamage: 2410n }, self),
    floatersOf({ targetId: 9n, critical: false, damageType: "PERSISTENT", shieldAbsorbed: 0n, hpDamage: 96n }, self),
    floatersOf({ targetId: self, critical: false, damageType: "DIRECT", shieldAbsorbed: 0n, hpDamage: 540n }, self),
    floatersOf({ targetId: self, critical: false, damageType: "DIRECT", shieldAbsorbed: 300n, hpDamage: 0n }, self),
  ].flat();
  return (
    <p className="fx-numbers">
      {rows.map((f, i) => (
        <span key={`${f.kind}:${i}`} className={`fx-number fx-number--${f.kind}`}>
          {f.text}
        </span>
      ))}
    </p>
  );
}

export function combatFxSample(state: SampleState): ReactNode {
  const note = (key: "loc.ui.hud.fx.loading" | "loc.ui.hud.fx.empty" | "loc.ui.hud.fx.error" | "loc.ui.hud.fx.low_quality"): ReactNode => (
    <p className="fx-note">{th(key)}</p>
  );
  switch (state) {
    case "loading":
      return <div className="gallery-screen gallery-screen--fx">{note("loc.ui.hud.fx.loading")}</div>;
    case "empty":
      return (
        <div className="gallery-screen gallery-screen--fx">
          {note("loc.ui.hud.fx.empty")}
          <StatusIcons statuses={[]} icon={renderIcon} />
        </div>
      );
    case "error":
      return (
        <div className="gallery-screen gallery-screen--fx">
          {note("loc.ui.hud.fx.error")}
          <StatusIcons statuses={[{ statusId: "unknown_status", stacks: 1 }]} icon={renderIcon} />
        </div>
      );
    case "disabled":
      return (
        <div className="gallery-screen gallery-screen--fx">
          {note("loc.ui.hud.fx.low_quality")}
          <Telegraphs low />
        </div>
      );
    default:
      return (
        <div className="gallery-screen gallery-screen--fx">
          <Telegraphs low={false} />
          <Numbers />
          <StatusIcons statuses={STATUSES} icon={renderIcon} />
        </div>
      );
  }
}
