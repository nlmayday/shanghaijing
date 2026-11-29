import type { ReactElement, ReactNode } from "react";
import { th } from "../../../i18n/hud";
import { cssNumbers } from "../../../ui/css-vars";
import type { UiTelemetry } from "../../../telemetry/ui-events";
import config from "./hud-config.json";
import { CycleIcon, NetIcon, SettingsIcon } from "./hud-icons";
import { rectById } from "./hud-layout";
import { HUD_ICONS } from "./hud-model";
import type { HudIconRenderer, HudMapShape, HudView } from "./hud-types";
import { MiniMap } from "./MiniMap";
import { ReasonButton } from "./ReasonButton";
import { SelfFrame } from "./SelfFrame";
import { StatusIcons } from "./StatusIcons";
import { TargetFrame } from "./TargetFrame";
import { useHudTelemetry } from "./use-hud-telemetry";
import { useHudView } from "./use-hud-view";
import "./hud.css";

export interface HudProps {
  /** 取当前展示数据；HUD 每 100 毫秒调用一次并做比较，没变化不渲染。 */
  readonly read: () => HudView;
  /** 想立刻刷新时（例如选中变化）由世界侧触发；返回取消函数。 */
  readonly subscribe?: (refresh: () => void) => () => void;
  readonly map: HudMapShape;
  /** 位图图标渲染（安全区、死亡、状态图标），由世界页注入。 */
  readonly renderIcon: HudIconRenderer;
  readonly onCycleTarget: () => void;
  readonly telemetry: UiTelemetry;
  readonly now: () => number;
}

function Slot({ id, children }: { readonly id: string; readonly children: ReactNode }): ReactElement {
  const r = rectById(id);
  return (
    <div className="hud__slot" data-testid={`hud-slot-${id}`} data-anchor={r.anchor} style={cssNumbers({ "--hx": r.x, "--hy": r.y, "--hw": r.w, "--hh": r.h })}>
      {children}
    </div>
  );
}

function cycleReason(view: HudView): string | undefined {
  if (view.self !== null && !view.self.alive) return th("loc.ui.hud.target.cycle_dead");
  return view.canCycle ? undefined : th("loc.ui.hud.target.cycle_none");
}

// UI-HUD-001 世界 HUD 的布局骨架。未实现的系统入口（背包、技能、聊天等）不显示；技能区由 P1-C10 加。
export default function Hud({ read, subscribe, map, renderIcon, onCycleTarget, telemetry, now }: HudProps): ReactElement {
  const view = useHudView(read, config.pollMs, subscribe);
  useHudTelemetry(telemetry, now, view);
  const net = th(`loc.ui.hud.net.${view.net}`);
  const reason = cycleReason(view);
  return (
    <div className="hud" data-testid="hud" role="group" aria-label={th("loc.ui.hud.label")}>
      <Slot id="self">
        <SelfFrame view={view} icon={renderIcon} />
      </Slot>
      {view.self?.inSafeZone ? (
        <Slot id="safe-zone">
          <div className="hud-safe" data-testid="hud-safe-zone">
            <span className="hud-safe__icon">
              {renderIcon(HUD_ICONS.safeZone, th("loc.ui.hud.safe_zone"))}
            </span>
            <span>{th("loc.ui.hud.safe_zone")}</span>
          </div>
        </Slot>
      ) : null}
      {view.self !== null && view.self.statuses.length > 0 ? (
        <Slot id="self-status">
          <StatusIcons statuses={view.self.statuses} icon={renderIcon} />
        </Slot>
      ) : null}
      <Slot id="target">
        <TargetFrame target={view.target} icon={renderIcon} />
      </Slot>
      <Slot id="target-cycle">
        <ReasonButton label={th("loc.ui.hud.target.cycle")} icon={<CycleIcon />} onPress={onCycleTarget} {...(reason !== undefined ? { disabledReason: reason } : {})} />
      </Slot>
      <Slot id="minimap">
        <MiniMap shape={map} self={view.selfPos} dots={view.dots} />
      </Slot>
      <Slot id="settings">
        <ReasonButton label={th("loc.ui.hud.settings")} icon={<SettingsIcon />} onPress={() => undefined} disabledReason={th("loc.ui.hud.settings_disabled")} />
      </Slot>
      <Slot id="net">
        <div className="hud-net" data-testid="hud-net" data-level={view.net} role="status" aria-label={net} title={net}>
          <NetIcon level={view.net} />
        </div>
      </Slot>
    </div>
  );
}
