import { describe, expect, it } from "vitest";
import type { TutorialStep } from "../app/panels/tutorial/tutorial-model";
import type { UiEvent } from "../telemetry/ui-events";
import { createFlowTracker } from "./tutorial-telemetry";

// ui.flow.progressed（06_data/03 §9：多步流程进入下一步或退出）：按服务端下发的当前一步记，不自己推进。
const step = (stepId: string, index: number, flowId = "tut_forced"): TutorialStep => ({ flowId, stepId, mode: "forced", index, total: 5, titleKey: "t", hintKey: "h", hudElements: [], highlights: [] });

describe("教学流程埋点", () => {
  it("进入每一步报一次（elapsed 从流程开始算）；同一步重复观察不重复报；流程结束报退出", () => {
    const events: UiEvent[] = [];
    const t = createFlowTracker((e) => events.push(e));
    t.observe(step("s1", 1), 1000);
    t.observe(step("s1", 1), 1500);
    t.observe(step("s2", 2), 4000);
    t.observe(null, 9000);
    t.observe(null, 9500);
    expect(events).toEqual([
      { name: "ui.flow.progressed", flow_id: "tut_forced", step: "s1", elapsed_ms: 0, resume: false },
      { name: "ui.flow.progressed", flow_id: "tut_forced", step: "s2", elapsed_ms: 3000, resume: false },
      { name: "ui.flow.progressed", flow_id: "tut_forced", step: "s2", elapsed_ms: 8000, exit_reason: "ended", resume: false },
    ]);
  });

  it("进世界时已在中间一步（重连、重新登录）记为续上（resume）", () => {
    const events: UiEvent[] = [];
    const t = createFlowTracker((e) => events.push(e));
    t.observe(step("s3", 3), 0);
    expect(events[0]).toMatchObject({ step: "s3", resume: true });
  });

  it("换了流程：先报上一个流程退出（被替换），再报新流程进入", () => {
    const events: UiEvent[] = [];
    const t = createFlowTracker((e) => events.push(e));
    t.observe(step("s1", 1), 0);
    t.observe(step("e1", 1, "tut_elite"), 100);
    expect(events.slice(1)).toEqual([
      { name: "ui.flow.progressed", flow_id: "tut_forced", step: "s1", elapsed_ms: 100, exit_reason: "replaced", resume: false },
      { name: "ui.flow.progressed", flow_id: "tut_elite", step: "e1", elapsed_ms: 0, resume: false },
    ]);
  });
});
