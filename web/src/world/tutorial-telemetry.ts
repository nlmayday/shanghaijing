// 教学流程埋点（ui.flow.progressed，06_data/03 §9：多步流程进入下一步或退出）。
// 只按服务端下发的当前一步记：进入新的一步报一次，流程结束或被别的流程替换时报退出；elapsed 从流程开始算。
import type { TutorialStep } from "../app/panels/tutorial/tutorial-model";
import type { UiEvent } from "../telemetry/ui-events";

export interface FlowTracker {
  observe(step: TutorialStep | null, nowMs: number): void;
}

interface Current {
  readonly flowId: string;
  readonly stepId: string;
  readonly startMs: number;
  readonly resume: boolean;
}

export function createFlowTracker(emit: (e: UiEvent) => void): FlowTracker {
  let cur: Current | null = null;
  const exit = (c: Current, nowMs: number, reason: string): void =>
    emit({ name: "ui.flow.progressed", flow_id: c.flowId, step: c.stepId, elapsed_ms: nowMs - c.startMs, exit_reason: reason, resume: c.resume });
  return {
    observe(step, nowMs) {
      if (step === null) {
        if (cur !== null) exit(cur, nowMs, "ended");
        cur = null;
        return;
      }
      if (cur !== null && cur.flowId === step.flowId && cur.stepId === step.stepId) return;
      if (cur !== null && cur.flowId !== step.flowId) {
        exit(cur, nowMs, "replaced");
        cur = null;
      }
      const next: Current = cur === null ? { flowId: step.flowId, stepId: step.stepId, startMs: nowMs, resume: step.index > 1 } : { ...cur, stepId: step.stepId };
      cur = next;
      emit({ name: "ui.flow.progressed", flow_id: next.flowId, step: next.stepId, elapsed_ms: nowMs - next.startMs, resume: next.resume });
    },
  };
}
