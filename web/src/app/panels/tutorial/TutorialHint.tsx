// 教学提示条：教学名、第几步、这一步的关键操作提示、跳过入口。
// 独立于对话框（DialogueBox）：对白可以跳过，关键操作提示一直在这里（02_requirements/14 §7.2 对话可立即跳过）。
import { useEffect, useRef, useState, type ReactElement } from "react";
import { tt } from "../../../i18n/tutorial";
import { Button, ConfirmDialog } from "../../../ui";
import type { TutorialGrant, TutorialSkipOffer, TutorialStep } from "./tutorial-model";

interface SkipState {
  readonly pending: boolean;
  readonly error: string | undefined;
}

function grantText(grants: readonly TutorialGrant[], resolve: (key: string) => string): string {
  const parts = grants.map((g) => (g.bound ? tt("loc.ui.tutorial.grant_bound", { name: resolve(g.nameKey), amount: g.amount }) : tt("loc.ui.tutorial.grant", { name: resolve(g.nameKey), amount: g.amount })));
  return parts.join(tt("loc.ui.tutorial.grant_sep"));
}

type DialogStatus = { readonly state: "idle" | "pending" } | { readonly state: "error"; readonly errorText: string };

function dialogStatus(skip: SkipState): DialogStatus {
  if (skip.pending) return { state: "pending" };
  return skip.error !== undefined ? { state: "error", errorText: skip.error } : { state: "idle" };
}

interface SkipForcedProps {
  readonly step: TutorialStep;
  readonly offer: TutorialSkipOffer;
  readonly skip: SkipState;
  readonly resolve: (key: string) => string;
  readonly onSkip: (requestId: string) => void;
}

/** 一键跳过强制教学：先用确认框说明还剩几步、直接获得什么，确认才报告。 */
function SkipForced({ step, offer, skip, resolve, onSkip }: SkipForcedProps): ReactElement {
  const [confirming, setConfirming] = useState(false);
  // 请求处理中结束且没有错误：跳过成功，关掉确认框，教学画面等服务端推教学结束后撤（C16 第 20 步，2026-12-30）。
  const wasPending = useRef(false);
  useEffect(() => {
    if (wasPending.current && !skip.pending && skip.error === undefined) setConfirming(false);
    wasPending.current = skip.pending;
  }, [skip.pending, skip.error]);
  const result = offer.grants.length > 0 ? tt("loc.ui.tutorial.skip_confirm.result", { grants: grantText(offer.grants, resolve) }) : tt("loc.ui.tutorial.skip_confirm.result_none");
  const facts = { object: tt("loc.ui.tutorial.skip_confirm.object", { left: step.total - step.index + 1 }), result };
  return (
    <>
      {/* 只在本地打开确认框，不是服务端请求，所以不用带请求锁的 Button；样式同 ui-button。 */}
      <button type="button" className="ui-button ui-button--secondary" data-state="idle" onClick={() => setConfirming(true)}>
        <span>{tt("loc.ui.tutorial.skip_forced")}</span>
      </button>
      {confirming ? (
        <ConfirmDialog
          title={tt("loc.ui.tutorial.skip_confirm.title")}
          facts={facts}
          confirmLabel={tt("loc.ui.tutorial.skip_confirm.ok")}
          {...dialogStatus(skip)}
          onConfirm={onSkip}
          onCancel={() => setConfirming(false)}
        >
          <p>{tt("loc.ui.tutorial.skip_confirm.body")}</p>
        </ConfirmDialog>
      ) : null}
    </>
  );
}

export interface TutorialHintProps {
  readonly step: TutorialStep;
  /** 一键跳过资格（只有就绪态、强制教学、服务端给了才有）。 */
  readonly offer: TutorialSkipOffer | null;
  /** 禁用原因（重连中等）：显示原因，不给跳过入口。 */
  readonly disabledReason: string | null;
  readonly skip: SkipState;
  readonly resolve: (key: string) => string;
  readonly onSkipForced: (requestId: string) => void;
  readonly onSkipOptional: (flowId: string) => void;
}

function Actions({ step, offer, disabledReason, skip, resolve, onSkipForced, onSkipOptional }: TutorialHintProps): ReactElement | null {
  if (disabledReason !== null) return null;
  if (step.mode === "optional") {
    return (
      <div className="tutorial-hint__actions">
        <Button label={tt("loc.ui.tutorial.skip_optional")} variant="secondary" state="idle" onPress={() => onSkipOptional(step.flowId)} />
      </div>
    );
  }
  if (offer === null) return null;
  return (
    <div className="tutorial-hint__actions">
      <SkipForced step={step} offer={offer} skip={skip} resolve={resolve} onSkip={onSkipForced} />
    </div>
  );
}

/** 提示文字下面的一行小字：禁用原因，或可跳过教学的“在哪里重看”。 */
function noteOf({ step, disabledReason }: TutorialHintProps): string | null {
  if (disabledReason !== null) return disabledReason;
  return step.mode === "optional" ? tt("loc.ui.tutorial.replay_where") : null;
}

/** 一行布局（技能栏上方、底部居中）：左边教学名与第几步，中间提示与小字，右边跳过入口。 */
export function TutorialHint(props: TutorialHintProps): ReactElement {
  const { step, resolve } = props;
  const note = noteOf(props);
  return (
    <div className="tutorial-hint" data-testid="tutorial-hint" data-mode={step.mode} role="status">
      <div className="tutorial-hint__head">
        <span className="tutorial-hint__title">{resolve(step.titleKey)}</span>
        <span className="tutorial-hint__progress">{tt("loc.ui.tutorial.progress", { index: step.index, total: step.total })}</span>
      </div>
      <div className="tutorial-hint__body">
        <p className="tutorial-hint__text">{resolve(step.hintKey)}</p>
        {note !== null ? <p className="tutorial-hint__note">{note}</p> : null}
      </div>
      <Actions {...props} />
    </div>
  );
}
