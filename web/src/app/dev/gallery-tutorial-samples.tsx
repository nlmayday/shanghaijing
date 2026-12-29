import type { ReactNode } from "react";
import { tt } from "../../i18n/tutorial";
import { createBufferedTelemetry } from "../../telemetry/ui-events";
import { Icon } from "../../ui";
import Hud from "../panels/hud/Hud";
import type { HudView } from "../panels/hud/hud-types";
import { TutorialHelp } from "../panels/tutorial/TutorialHelp";
import { TutorialOverlay } from "../panels/tutorial/TutorialOverlay";
import type { MarkerProjector } from "../panels/tutorial/TutorialMarks";
import { hudWhitelist, type TutorialHelpEntry, type TutorialStep, type TutorialView } from "../panels/tutorial/tutorial-model";
import { placeholderForcedSteps } from "../panels/tutorial/tutorial-placeholder";
import { worldScale } from "../../world/camera-frame";
import renderConfig from "../../world/render-config.json";
import { worldToScreen } from "../../world/projection";
import { SAMPLE_MAP, SAMPLE_READY_VIEW } from "./gallery-hud-samples";
import type { SampleState } from "./gallery-samples";

// P2-C09 样张：新手引导覆盖层与帮助里的重看列表，各五种状态。数据是写死的示例（服务端下发步骤的样子），不连服务端。
// 强制教学的示例角色是刚建好的新角色（境界节点 1）；帮助列表的示例角色与其他样张一致（SAMPLE_ROLE_NODE，三条可跳过教学都已解锁）。

const noop = (): void => undefined;
const telemetry = createBufferedTelemetry();
const NEW_ROLE_NODE = 1;

/** 02_requirements/14 §7.2 的五步：取占位配置（合同前；每步放出的 HUD 元素由服务端随步骤下发）。 */
export const SAMPLE_FORCED_STEPS: readonly TutorialStep[] = placeholderForcedSteps();

/** 示例镜头中心：样张角色站的位置（SAMPLE_READY_VIEW.selfPos），镜头跟着角色。 */
const CAMERA = SAMPLE_READY_VIEW.selfPos;
/** 世界画面逻辑像素到 HUD 单位（固定像素，1 单位 = 1 CSS 像素）的比例：参照窗口下的世界缩放。 */
const REF = renderConfig.camera.referenceWindow;
const PX_TO_U = worldScale(REF.width, REF.height);

/** 世界标记投影的示例：世界坐标（米）按镜头中心投影到屏幕（与世界层同一套等距投影），镜头动了重新投影。 */
export const sampleProjectMarker: MarkerProjector = (pos) => {
  const at = worldToScreen(pos);
  const center = worldToScreen(CAMERA);
  return { x: (at.sx - center.sx) * PX_TO_U, y: (at.sy - center.sy) * PX_TO_U };
};

/** 服务端允许一键跳过时给的示例：同等绑定基础武器，不发其他资源。 */
const SKIP_OFFER = { grants: [{ nameKey: "loc.ui.tutorial.sample.weapon", amount: 1, bound: true }] };

const optional = (name: string, highlight: TutorialStep["highlights"][number]): TutorialStep => ({
  flowId: `tutorial.${name}`,
  stepId: `tutorial.${name}.1`,
  mode: "optional",
  index: 1,
  total: 1,
  titleKey: `loc.ui.tutorial.sample.${name}.title`,
  hintKey: `loc.ui.tutorial.sample.${name}.hint`,
  hudElements: [],
  highlights: [highlight],
});

/** 02_requirements/14 §7.3 的三条可跳过教学示例（整屏预览 step=6、7、8）：精英预警、属性比较、分解与锁定。 */
export const SAMPLE_OPTIONAL_STEPS: readonly TutorialStep[] = [
  optional("elite", { kind: "move" }),
  optional("compare", { kind: "world", markerId: "loot", pos: { x: 54, y: 33 } }),
  optional("lock", { kind: "hud", element: "self" }),
];

/** 第 n 步的就绪视图：1–5 是强制教学，6–8 是可跳过教学，超出范围取第一步。一键跳过只对强制教学给。 */
export function sampleTutorialView(n: number): TutorialView {
  const all = [...SAMPLE_FORCED_STEPS, ...SAMPLE_OPTIONAL_STEPS];
  const step = all[n - 1] ?? all[0] ?? null;
  return { phase: "ready", step, skipOffer: step?.mode === "forced" ? SKIP_OFFER : null };
}

/** 新角色的 HUD：与教学同一屏时自身框显示境界节点 1。 */
export function newRoleHudView(base: HudView): HudView {
  return base.self === null ? base : { ...base, self: { ...base.self, realmNode: NEW_ROLE_NODE } };
}

const overlayProps = { projectMarker: sampleProjectMarker, onFlowProgressed: noop, onSkipForced: noop, onSkipOptional: noop, onRetry: noop } as const;

function onHud(view: TutorialView): ReactNode {
  const hud = newRoleHudView(SAMPLE_READY_VIEW);
  const visible = hudWhitelist(view);
  return (
    <div className="gallery-screen gallery-screen--hud">
      <Hud read={() => hud} map={SAMPLE_MAP} renderIcon={(id, label, fallback) => <Icon id={id} label={label} fallback={fallback} />} onCycleTarget={noop} onCast={noop} onAimPreview={noop} onRespawn={noop} onRetryNet={noop} onBackToLogin={noop} telemetry={telemetry} now={() => 0} {...(visible !== undefined ? { visibleElements: visible } : {})} />
      <TutorialOverlay view={view} {...overlayProps} />
    </div>
  );
}

// 正常态：第二步（普攻击败狐灵），带一键跳过入口；禁用态：重连中，仍显示服务端记录的第一步。
export function tutorialSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
      return onHud({ phase: "loading" });
    case "empty":
      return (
        <span className="gallery-col">
          {onHud({ phase: "ready", step: null, skipOffer: null })}
          <small>{tt("loc.ui.tutorial.gallery_empty")}</small>
        </span>
      );
    case "error":
      return onHud({ phase: "error", errorText: tt("loc.ui.tutorial.sample.error") });
    case "disabled":
      return onHud({ phase: "disabled", step: SAMPLE_FORCED_STEPS[0] ?? null, disabledReason: tt("loc.ui.tutorial.sample.disabled") });
    default:
      return onHud(sampleTutorialView(2));
  }
}

const help = (flowId: string, name: string, state: TutorialHelpEntry["state"]): TutorialHelpEntry => ({
  flowId,
  titleKey: `loc.ui.tutorial.sample.${name}.title`,
  descKey: `loc.ui.tutorial.sample.${name}.desc`,
  state,
});

/** 炼气后期的示例角色：精英预警已完成、属性比较跳过过、分解与锁定还没看。 */
export const HELP_ENTRIES: readonly TutorialHelpEntry[] = [
  help("tutorial.elite_warning", "elite", "done"),
  help("tutorial.stat_compare", "compare", "skipped"),
  help("tutorial.lock_salvage", "lock", "available"),
];

export function tutorialHelpSample(state: SampleState): ReactNode {
  const common = { entries: HELP_ENTRIES, onReplay: noop } as const;
  switch (state) {
    case "loading":
      return <TutorialHelp {...common} view="loading" />;
    case "empty":
      return <TutorialHelp {...common} view="ready" entries={[]} />;
    case "error":
      return <TutorialHelp {...common} view="error" errorText={tt("loc.ui.tutorial.sample.error")} onRetry={noop} />;
    case "disabled":
      return <TutorialHelp {...common} view="disabled" disabledReason={tt("loc.ui.tutorial.sample.help_disabled")} />;
    default:
      return <TutorialHelp {...common} view="ready" replayingId={null} />;
  }
}
