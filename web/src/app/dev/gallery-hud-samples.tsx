import type { ReactNode } from "react";
import { t } from "../../i18n";
import { createBufferedTelemetry } from "../../telemetry/ui-events";
import { Icon } from "../../ui";
import Hud from "../panels/hud/Hud";
import { EMPTY_HUD_VIEW, type HudMapShape, type HudView } from "../panels/hud/hud-types";
import type { SampleState } from "./gallery-samples";

// 世界 HUD 样张：五种状态各一个（加载、空、正常、错误、禁用=自身倒下）。数据是写死的示例，不连世界。

const noop = (): void => undefined;
const telemetry = createBufferedTelemetry();

const MAP: HudMapShape = {
  widthM: 120,
  heightM: 90,
  safeZones: [{ kind: "circle", x: 25, y: 25, r: 14 }],
};

const SELF = { name: t("loc.ui.gallery.sample.role_a"), realmNode: 3, hp: 82, hpMax: 120, mp: 36, mpMax: 60, shield: 0, alive: true, inSafeZone: false, statuses: [] } as const;
const DOTS: HudView["dots"] = [
  { x: 60, y: 45, kind: "monster" },
  { x: 70, y: 50, kind: "monster" },
  { x: 40, y: 30, kind: "player" },
];

const READY: HudView = {
  ...EMPTY_HUD_VIEW,
  phase: "ready",
  self: { ...SELF, statuses: [{ statusId: "sword_qi", stacks: 2 }] },
  target: { id: "7", kind: "monster", name: "", templateId: "m101", hp: 40, hpMax: 90, shield: 0, distanceM: 6.4, statuses: [{ statusId: "flaw", stacks: 1 }] },
  selfPos: { x: 50, y: 40 },
  dots: DOTS,
  canCycle: true,
};

function viewFor(state: SampleState): HudView {
  switch (state) {
    case "loading":
      return EMPTY_HUD_VIEW;
    case "empty":
      return { ...READY, self: { ...SELF, inSafeZone: true }, target: null, dots: [], canCycle: false };
    case "error":
      return { ...EMPTY_HUD_VIEW, phase: "error", net: "down" };
    case "disabled":
      return { ...READY, self: { ...SELF, hp: 0, alive: false }, net: "weak", canCycle: false };
    default:
      return READY;
  }
}

export function hudSample(state: SampleState): ReactNode {
  const view = viewFor(state);
  return (
    <div className="gallery-screen gallery-screen--hud">
      <Hud read={() => view} map={MAP} renderIcon={(id, label) => <Icon id={id} label={label} />} onCycleTarget={noop} telemetry={telemetry} now={() => 0} />
    </div>
  );
}
