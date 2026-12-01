// 世界页调试面板：帧率、单位数、角色位置，以及模拟源与区域调试色的开关。
// 只在开发构建里存在：WorldPage 用 __SHJ_DEV_PAGES__ 常量守着动态导入，正式构建整块不打包。
import { useEffect, useMemo, useState, type ReactElement } from "react";
import { t } from "../i18n";
import { cssNumbers } from "../ui/css-vars";
import { debugPanelVars } from "./debug-layout";

export interface DebugStats {
  readonly fps: number;
  readonly units: number;
  readonly x: number;
  readonly y: number;
}

export interface DebugPanelProps {
  readonly probe: (() => DebugStats) | null;
  readonly simulated: boolean;
  readonly units: number;
  readonly unitsMax: number;
  readonly unitsStep: number;
  readonly onUnits: (n: number) => void;
  readonly zones: boolean;
  readonly onZones: (visible: boolean) => void;
}

const REFRESH_MS = 250;
const ZERO: DebugStats = { fps: 0, units: 0, x: 0, y: 0 };

export default function DebugPanel(props: DebugPanelProps): ReactElement {
  const { probe } = props;
  const [stats, setStats] = useState<DebugStats>(ZERO);
  const vars = useMemo(() => cssNumbers(debugPanelVars()), []);
  useEffect(() => {
    if (probe === null) return undefined;
    const timer = window.setInterval(() => setStats(probe()), REFRESH_MS);
    return () => window.clearInterval(timer);
  }, [probe]);
  return (
    <div className="world__debug" data-viewport="hud-pc" style={vars} data-testid="world-debug" data-x={stats.x.toFixed(2)} data-y={stats.y.toFixed(2)}>
      <span>{t("loc.ui.world.fps", { fps: stats.fps })}</span>
      <span>{t("loc.ui.world.units", { count: stats.units })}</span>
      {props.simulated ? (
        <label className="world__units">
          <span>{t("loc.ui.world.unit_count")}</span>
          <input
            type="range"
            min={0}
            max={props.unitsMax}
            step={props.unitsStep}
            value={props.units}
            data-testid="world-units"
            onChange={(e) => props.onUnits(Number(e.target.value))}
          />
        </label>
      ) : null}
      <label className="world__units">
        <span>{t("loc.ui.world.zones")}</span>
        <input type="checkbox" checked={props.zones} data-testid="world-zones" onChange={(e) => props.onZones(e.target.checked)} />
      </label>
      <span>{t("loc.ui.world.position", { x: stats.x.toFixed(1), y: stats.y.toFixed(1) })}</span>
      {props.simulated ? <span>{t("loc.ui.world.simulated")}</span> : null}
      <a className="world__back" href="#/">
        {t("loc.ui.app.back_home")}
      </a>
    </div>
  );
}
