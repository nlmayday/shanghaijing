import type { ReactNode } from "react";
import { t } from "../../i18n";
import { createBufferedTelemetry } from "../../telemetry/ui-events";
import { Icon } from "../../ui";
import Hud from "../panels/hud/Hud";
import { DeathPanel } from "../panels/hud/DeathPanel";
import { LostDialog, NetBadge, NetBanner } from "../panels/hud/NetStatus";
import { EMPTY_HUD_VIEW, IDLE_LINK, type HudDeath, type HudMapShape, type HudView } from "../panels/hud/hud-types";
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
      <Hud read={() => view} map={MAP} renderIcon={(id, label) => <Icon id={id} label={label} />} onCycleTarget={noop} onRespawn={noop} onRetryNet={noop} onBackToLogin={noop} telemetry={telemetry} now={() => 0} />
    </div>
  );
}

const renderIcon = (id: Parameters<typeof Icon>[0]["id"], label: string) => <Icon id={id} label={label} />;
const DEATH: HudDeath = { remainingSec: 0, canRespawn: true, pending: false, failure: null };

// UI-HUD-006 死亡与复活样张：按钮的五种状态（可用、等待、成功、错误、禁用=倒计时）。
export function deathSample(state: SampleState): ReactNode {
  const death: HudDeath =
    state === "pending"
      ? { ...DEATH, pending: true }
      : state === "error"
        ? { ...DEATH, failure: t("loc.err.respawn_not_ready") }
        : state === "disabled"
          ? { remainingSec: 5, canRespawn: false, pending: false, failure: null }
          : DEATH;
  return <DeathPanel death={death} net="ok" icon={renderIcon} onRespawn={noop} inline {...(state === "success" ? { preview: "success" as const } : {})} />;
}

// UI-HUD-009 网络状态样张：加载=重连中，空=正常（带延迟），正常=弱网，错误=已断开可重试，禁用=被顶号。
export function netStatusSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
      return <NetBanner level="reconnecting" link={{ ...IDLE_LINK, attempt: 2 }} onRetry={noop} />;
    case "empty":
      return <NetBadge level="ok" link={{ ...IDLE_LINK, rttMs: 48 }} />;
    case "error":
      return <NetBanner level="down" link={{ ...IDLE_LINK, attempt: 6, canRetry: true }} onRetry={noop} />;
    case "disabled":
      return <LostDialog lost="taken-over" onBackToLogin={noop} inline />;
    default:
      return <NetBadge level="weak" link={{ ...IDLE_LINK, rttMs: 420 }} />;
  }
}
