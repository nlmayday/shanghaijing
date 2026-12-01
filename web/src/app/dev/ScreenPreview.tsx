import { useMemo, type ReactElement } from "react";
import { lookupCopy, t } from "../../i18n";
import { createAccountStore, type AccountClient, type RosterState } from "../../state/account";
import { createBufferedTelemetry } from "../../telemetry/ui-events";
import { Icon } from "../../ui";
import { LoginScreen } from "../account/LoginScreen";
import Hud from "../panels/hud/Hud";
import { EMPTY_SKILL_BAR, type HudSkill, type HudSkillBar } from "../panels/hud/skill-types";
import type { HudView } from "../panels/hud/hud-types";
import { CreateCharacterScreen } from "../panels/roster/CreateCharacterScreen";
import { RosterScreen } from "../panels/roster/RosterScreen";
import { character } from "../panels/roster/test-helpers";
import { SAMPLE_MAP, SAMPLE_READY_VIEW } from "./gallery-hud-samples";
import "./gallery.css";

// 整屏预览（只在开发构建里有路由）：#/dev/screens?s=login|register|roster|create|hud。
// 用写死的示例数据把一个界面铺满视口，给视觉打磨与截图验收用；不连服务器。

const SCREENS = ["login", "register", "roster", "create", "hud"] as const;
type ScreenId = (typeof SCREENS)[number];

const noop = (): void => undefined;
const never = (): Promise<never> => new Promise<never>(() => undefined);
const telemetry = createBufferedTelemetry();
const SAMPLE_LOGIN_MS = Date.UTC(2026, 10, 29, 12, 0);

function screenOf(hash: string): ScreenId {
  const s = new URLSearchParams(hash.split("?")[1] ?? "").get("s");
  return (SCREENS as readonly string[]).includes(s ?? "") ? (s as ScreenId) : "login";
}

function previewStore() {
  const client = { register: never, login: never } as unknown as AccountClient;
  const memory = new Map<string, string>();
  const storage = { getItem: (k: string) => memory.get(k) ?? null, setItem: (k: string, v: string) => void memory.set(k, v), removeItem: (k: string) => void memory.delete(k) };
  return createAccountStore({ client, now: () => 0, storage, newRequestId: () => "preview" });
}

const ROSTER: RosterState = {
  status: "ready",
  slotCount: 4,
  openClassIds: ["qmj"],
  characters: [
    character({ id: "c1", name: t("loc.ui.gallery.sample.role_a"), login: SAMPLE_LOGIN_MS }),
    character({ id: "c2", name: t("loc.ui.gallery.sample.role_b"), node: 2, login: SAMPLE_LOGIN_MS }),
  ],
};

const key = (skillId: string, slot: HudSkill["slot"], over: Partial<HudSkill> = {}): HudSkill => ({
  skillId,
  slot,
  name: lookupCopy(`loc.skill.${skillId}.name`),
  aimKind: "direction",
  shape: { kind: "sector", radiusM: 2.5, angleDeg: 90 },
  rangeM: 2.5,
  unlocked: true,
  cooldownLeftMs: 0,
  cooldownTotalMs: 5000,
  resourceShort: false,
  noTarget: false,
  outOfRange: false,
  ...over,
});

/** P1 节点 1：普攻加两个门派技能（一个冷却中），第三个门派位锁定。 */
const P1_BAR: HudSkillBar = {
  ...EMPTY_SKILL_BAR,
  skills: [
    key("qmj_a0", "basic", { aimKind: "target", shape: { kind: "single" }, cooldownTotalMs: 0 }),
    key("qmj_a1", "s1", { cooldownLeftMs: 2300 }),
    key("qmj_a2", "s2", { shape: { kind: "dash", lengthM: 6 } }),
  ],
};
const HUD_VIEW: HudView = { ...SAMPLE_READY_VIEW, skillBar: P1_BAR };

function Screen({ id }: { readonly id: ScreenId }): ReactElement {
  const store = useMemo(previewStore, []);
  switch (id) {
    case "login":
    case "register":
      return <LoginScreen store={store} telemetry={telemetry} now={() => 0} initialMode={id} />;
    case "roster":
      return <RosterScreen roster={ROSTER} selectingId={null} enterFailure={null} onEnter={noop} onCreate={noop} onRetry={noop} onLogout={noop} />;
    case "create":
      return <CreateCharacterScreen openClassIds={["qmj"]} pending={false} error={null} onSubmit={noop} onBack={noop} />;
    case "hud":
      return (
        <div className="preview-world">
          <Hud read={() => HUD_VIEW} map={SAMPLE_MAP} renderIcon={(i, label) => <Icon id={i} label={label} />} onCycleTarget={noop} onCast={noop} onAimPreview={noop} onRespawn={noop} onRetryNet={noop} onBackToLogin={noop} telemetry={telemetry} now={() => 0} />
        </div>
      );
  }
}

export default function ScreenPreview(): ReactElement {
  return (
    <div className="preview" data-testid="screen-preview">
      <Screen id={screenOf(window.location.hash)} />
    </div>
  );
}
