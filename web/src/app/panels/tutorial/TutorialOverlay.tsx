// 新手引导覆盖层（P2-C09；02_requirements/14 §7.2、§7.3；04_ux/01 §8；04_ux/02 §6.1）。
// 只吃服务端给的“当前步骤”：不自己记步骤、不判定完成，断线重连后显示服务端给的那一步。
// 叠在 HUD 上，与 HUD 同一套设计单位（data-viewport="hud-pc"）；HUD 该显示哪些元素由调用方用 hudWhitelist 交给 Hud。
// 每一步进入与退出报告 onFlowProgressed，由调用方发 ui.flow.progressed（06_data/03 §9）。
import { useEffect, useRef, type ReactElement } from "react";
import { tt, tutorialText } from "../../../i18n/tutorial";
import { Button } from "../../../ui";
import { cssNumbers } from "../../../ui/css-vars";
import { HINT_RECT, HINT_Y_BELOW_BOSS, HINT_Y_BELOW_LOW_BOSS } from "./tutorial-layout";
import { TutorialHint } from "./TutorialHint";
import { TutorialMarks, type EmptyHud, type MarkerProjector } from "./TutorialMarks";
import { currentStep, type FlowEdge, type TutorialView } from "./tutorial-model";
import "./tutorial.css";

export interface TutorialOverlayProps {
  readonly view: TutorialView;
  /** 系统窗口盖住提示条时让开（只藏起来、位置不变，好再量）；总指挥 2026-12-26。 */
  readonly hintYielded?: boolean;
  /** 服务端下发的文案键怎样取文字；默认先查主表再查引导表，缺键显示键名并上报。 */
  readonly resolve?: (key: string) => string;
  /** 世界标记（目标光圈）投影到屏幕，由世界层提供；不给时不画光圈。 */
  readonly projectMarker?: MarkerProjector;
  /** 哪些 HUD 元素当前空着（不画高亮框）；不给时都当有内容。 */
  readonly emptyHud?: EmptyHud;
  /** 一键跳过已发出、等结果。 */
  readonly skipPending?: boolean;
  /** 一键跳过被服务端拒绝的原因。 */
  readonly skipError?: string;
  readonly onFlowProgressed: (stepId: string, edge: FlowEdge) => void;
  readonly onSkipForced: (requestId: string) => void;
  readonly onSkipOptional: (flowId: string) => void;
  readonly onRetry?: () => void;
}

/** 步骤变化时先报上一步 exit，再报新一步 enter；同一步重渲染不重复；卸载时报 exit。 */
function useFlowProgress(stepId: string | null, report: (stepId: string, edge: FlowEdge) => void): void {
  const latest = useRef(report);
  latest.current = report;
  useEffect(() => {
    if (stepId === null) return undefined;
    latest.current(stepId, "enter");
    return () => latest.current(stepId, "exit");
  }, [stepId]);
}

const hintStyle = cssNumbers({ "--hx": HINT_RECT.x, "--hy": HINT_RECT.y, "--hw": HINT_RECT.w, "--hh": HINT_RECT.h, "--hy-boss": HINT_Y_BELOW_BOSS, "--hy-boss-low": HINT_Y_BELOW_LOW_BOSS });

/** 加载与读取失败：只在提示条位置给一句说明，不画高亮、不限制 HUD，玩家照常能移动和战斗。 */
function Note({ view, onRetry }: { readonly view: TutorialView; readonly onRetry: (() => void) | undefined }): ReactElement | null {
  if (view.phase !== "loading" && view.phase !== "error") return null;
  const error = view.phase === "error";
  return (
    <div className="hud__slot tutorial-slot" data-anchor={HINT_RECT.anchor} style={hintStyle}>
      <div className="tutorial-note" data-testid="tutorial-note" data-kind={error ? "error" : "loading"} role={error ? "alert" : "status"}>
        <span>{error ? view.errorText : tt("loc.ui.tutorial.loading")}</span>
        {error && onRetry !== undefined ? <Button label={tt("loc.ui.tutorial.retry")} variant="secondary" state="idle" onPress={onRetry} /> : null}
      </div>
    </div>
  );
}

export function TutorialOverlay({ view, resolve = tutorialText, projectMarker, emptyHud, skipPending = false, skipError, hintYielded = false, onFlowProgressed, onSkipForced, onSkipOptional, onRetry }: TutorialOverlayProps): ReactElement {
  const step = currentStep(view);
  useFlowProgress(step?.stepId ?? null, onFlowProgressed);
  const offer = view.phase === "ready" && step?.mode === "forced" ? view.skipOffer : null;
  return (
    <div className="hud tutorial" data-viewport="hud-pc" data-testid="tutorial-overlay" data-state={view.phase} role="group" aria-label={tt("loc.ui.tutorial.label")}>
      <Note view={view} onRetry={onRetry} />
      {step !== null ? (
        <>
          <TutorialMarks highlights={step.highlights} project={projectMarker} {...(emptyHud !== undefined ? { emptyHud } : {})} />
          <div className="hud__slot tutorial-slot" data-anchor={HINT_RECT.anchor} data-yield={hintYielded ? true : undefined} style={hintStyle}>
            <TutorialHint
              step={step}
              offer={offer}
              disabledReason={view.phase === "disabled" ? view.disabledReason : null}
              skip={{ pending: skipPending, error: skipError }}
              resolve={resolve}
              onSkipForced={onSkipForced}
              onSkipOptional={onSkipOptional}
            />
          </div>
        </>
      ) : null}
    </div>
  );
}
