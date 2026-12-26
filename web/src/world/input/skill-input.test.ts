import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EnvelopeSchema } from "../../gen/shj/v1/common_pb";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { CastStartedSchema, SkillResolvedSchema, CastOutcome } from "../../gen/shj/v1/world_combat_pb";
import { WorldEventSchema, WorldTickUpdateSchema } from "../../gen/shj/v1/world_pb";
import type { DownlinkMessage } from "../../net";
import type { KnownPayload } from "../../net/codec";
import { testDisplayOf } from "../testing/skill-displays";
import { createSkillInput, type SkillInputDeps, type SkillTargetInfo } from "./skill-input";

function setup(over: Partial<SkillInputDeps> = {}) {
  const sent: KnownPayload[] = [];
  const listeners = new Set<(m: DownlinkMessage) => void>();
  const timers: { fn: () => void; ms: number; live: boolean }[] = [];
  let seq = 0;
  let target: SkillTargetInfo | null = { id: 7n, position: { xMm: 9000, yMm: 6000 } };
  let changes = 0;
  const input = createSkillInput({
    pendingTimeoutMs: 3000,
    nextCastSeq: () => (seq += 1),
    send: (p) => {
      sent.push(p);
      return `req-${sent.length}`;
    },
    subscribeDownlink: (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    selfPosition: () => ({ xMm: 5000, yMm: 6000 }),
    selfFacingMdeg: () => 90000,
    target: () => target,
    display: testDisplayOf,
    copyOfError: (code) => `E${code}`,
    timeoutText: () => "超时",
    noTargetText: () => "无目标",
    selfEntityId: () => 1n,
    interruptedText: () => "被打断",
    schedule: (fn, ms) => {
      const t = { fn, ms, live: true };
      timers.push(t);
      return () => {
        t.live = false;
      };
    },
    onChange: () => (changes += 1),
    ...over,
  });
  const emit = (m: DownlinkMessage): void => listeners.forEach((l) => l(m));
  const submit = () => sent.map((p) => (p.case === "skillSubmit" ? p.value : null));
  return { input, sent, emit, timers, submit, setTarget: (t: SkillTargetInfo | null) => (target = t), changes: () => changes };
}

const errorMsg = (requestId: string, code: ErrorCode): DownlinkMessage => ({
  kind: "response",
  requestId,
  envelope: create(EnvelopeSchema, { payload: { case: "error", value: { code, detail: "", fieldPaths: [] } } }) as unknown as DownlinkMessage["envelope"],
});

const eventMsg = (event: Parameters<typeof create<typeof WorldEventSchema>>[1]): DownlinkMessage => ({
  kind: "push",
  requestId: "",
  envelope: create(EnvelopeSchema, {
    payload: { case: "worldTickUpdate", value: create(WorldTickUpdateSchema, { events: [create(WorldEventSchema, event)] }) },
  }) as unknown as DownlinkMessage["envelope"],
});

const started = (castSeq: number) => eventMsg({ event: { case: "castStarted", value: create(CastStartedSchema, { castSeq, skillId: "qmj_a1", casterEntityId: 1n }) } });
const resolved = (castSeq: number) =>
  eventMsg({ event: { case: "skillResolved", value: create(SkillResolvedSchema, { castSeq, skillId: "qmj_a1", outcome: CastOutcome.COMMITTED }) } });

describe("技能输入：提交意图", () => {
  it("方向技能：拖拽方向换成朝向（千分之一度，0 为东、逆时针），不带结果字段", () => {
    const h = setup();
    expect(h.input.cast("qmj_a1", { dir: { x: 0, y: 1 }, fraction: 1 })).toBe(true);
    const s = h.submit()[0]!;
    expect(s.skillId).toBe("qmj_a1");
    expect(s.castSeq).toBe(1);
    expect(s.facing?.angleMdeg).toBe(90000);
    expect(s.targetEntityId).toBe(0n);
  });

  it("方向技能朝西南：角度落在 [0, 360000)", () => {
    const h = setup();
    h.input.cast("qmj_a1", { dir: { x: -1, y: -1 }, fraction: 1 });
    expect(h.submit()[0]?.facing?.angleMdeg).toBe(225000);
  });

  it("方向技能点一下（没有拖拽）：有目标朝目标，没有目标朝自己当前朝向", () => {
    const h = setup();
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    expect(h.submit()[0]?.facing?.angleMdeg).toBe(0);
    h.setTarget(null);
    h.emit(started(1));
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    expect(h.submit()[1]?.facing?.angleMdeg).toBe(90000);
  });

  it("单体技能：带选中目标；没有目标不发送并提示", () => {
    const h = setup();
    h.input.cast("qmj_s2", { dir: null, fraction: 0 });
    expect(h.submit()[0]?.targetEntityId).toBe(7n);
    const g = setup();
    g.setTarget(null);
    expect(g.input.cast("qmj_s2", { dir: null, fraction: 0 })).toBe(false);
    expect(g.sent).toHaveLength(0);
    expect(g.input.ui().failure?.text).toBe("无目标");
  });

  // P2-C12 客户端预备：施放时带哪个目标、用哪一段的指向，与技能键同一份事实（world/skill-facts.ts）。
  it("友方或自己的技能没选中友方：带自己为目标（与技能键的默认对自己一致）", () => {
    const h = setup({ stageFor: () => ({ aimKind: "target", rangeM: 5, targetId: 1n }) });
    h.input.cast("qmj_s2", { dir: null, fraction: 0 });
    expect(h.submit()[0]?.targetEntityId).toBe(1n);
  });

  it("友方技能没有友方目标：不发送，提示用细分原因", () => {
    const h = setup({ stageFor: () => ({ aimKind: "target", rangeM: 5, targetId: null, blockText: "需要友方目标" }) });
    expect(h.input.cast("qmj_s2", { dir: null, fraction: 0 })).toBe(false);
    expect(h.sent).toHaveLength(0);
    expect(h.input.ui().failure?.text).toBe("需要友方目标");
  });

  it("二段窗口开着：按第二段的指向提交同一个技能 ID（第一段是方向，第二段指定目标）", () => {
    const h = setup({ stageFor: () => ({ aimKind: "target", rangeM: 8, targetId: 7n }) });
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    expect(h.submit()[0]).toMatchObject({ skillId: "qmj_a1", targetEntityId: 7n });
    expect(h.submit()[0]?.facing).toBeUndefined();
  });

  it("没有给 stageFor 或它返回 null：照现在按技能显示数据提交", () => {
    const h = setup({ stageFor: () => null });
    h.input.cast("qmj_s2", { dir: null, fraction: 0 });
    expect(h.submit()[0]?.targetEntityId).toBe(7n);
  });

  it("地面技能：拖拽时落点 = 自己 + 方向 × 距离 × 拖拽比例（毫米整数）", () => {
    const h = setup();
    h.input.cast("qmj_q2", { dir: { x: 1, y: 0 }, fraction: 0.5 });
    expect(h.submit()[0]?.targetPosition).toMatchObject({ xMm: 5000 + 2500, yMm: 6000 });
  });

  it("地面技能点一下：有目标落在目标脚下，没有目标落在朝向上的最大距离处", () => {
    const h = setup();
    h.input.cast("qmj_q2", { dir: null, fraction: 0 });
    expect(h.submit()[0]?.targetPosition).toMatchObject({ xMm: 9000, yMm: 6000 });
    const g = setup();
    g.setTarget(null);
    g.input.cast("qmj_q2", { dir: null, fraction: 0 });
    expect(g.submit()[0]?.targetPosition).toMatchObject({ xMm: 5000, yMm: 6000 + 5000 });
  });

  it("以自己为中心的技能：只带技能 ID", () => {
    const h = setup();
    h.input.cast("qmj_q1", { dir: null, fraction: 0 });
    const s = h.submit()[0]!;
    expect(s.targetEntityId).toBe(0n);
    expect(s.targetPosition).toBeUndefined();
    expect(s.facing).toBeUndefined();
  });

  it("castSeq 逐次递增，与调用方共用同一个序号源", () => {
    const h = setup();
    h.input.cast("qmj_q1", { dir: null, fraction: 0 });
    h.emit(started(1));
    h.input.cast("qmj_q1", { dir: null, fraction: 0 });
    expect(h.submit().map((s) => s?.castSeq)).toEqual([1, 2]);
  });
});

describe("技能输入：等待与结果", () => {
  it("提交后在收到结果前处于等待；同一个技能重复按键不再发送", () => {
    const h = setup();
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    expect(h.input.ui().pendingSkillId).toBe("qmj_a1");
    expect(h.input.cast("qmj_a1", { dir: null, fraction: 0 })).toBe(false);
    expect(h.sent).toHaveLength(1);
  });

  it("收到本次施法的 CastStarted 后恢复", () => {
    const h = setup();
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    h.emit(started(99));
    expect(h.input.ui().pendingSkillId).toBe("qmj_a1");
    h.emit(started(1));
    expect(h.input.ui()).toEqual({ pendingSkillId: null, failure: null });
  });

  it("瞬发技能只收到 SkillResolved 也恢复", () => {
    const h = setup();
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    h.emit(resolved(1));
    expect(h.input.ui().pendingSkillId).toBeNull();
  });

  it("服务端拒绝（ErrorReply 带回请求 ID）：恢复并给出原因，原因用错误码文案", () => {
    const h = setup();
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    h.emit(errorMsg("req-other", ErrorCode.SKILL_ON_COOLDOWN));
    expect(h.input.ui().pendingSkillId).toBe("qmj_a1");
    h.emit(errorMsg("req-1", ErrorCode.SKILL_ON_COOLDOWN));
    const ui = h.input.ui();
    expect(ui.pendingSkillId).toBeNull();
    expect(ui.failure).toMatchObject({ skillId: "qmj_a1", text: `E${ErrorCode.SKILL_ON_COOLDOWN}` });
  });

  it("连续两次同样的拒绝，failure.n 递增，界面能重新提示", () => {
    const h = setup();
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    h.emit(errorMsg("req-1", ErrorCode.SKILL_ON_COOLDOWN));
    const n1 = h.input.ui().failure?.n ?? 0;
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    h.emit(errorMsg("req-2", ErrorCode.SKILL_ON_COOLDOWN));
    expect(h.input.ui().failure?.n).toBe(n1 + 1);
  });

  it("再次成功提交时清掉上一次的失败原因", () => {
    const h = setup();
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    h.emit(errorMsg("req-1", ErrorCode.SKILL_ON_COOLDOWN));
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    expect(h.input.ui().failure).toBeNull();
  });

  it("超时没有结果：恢复并提示，不一直卡在等待", () => {
    const h = setup();
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    expect(h.timers[0]?.ms).toBe(3000);
    h.timers[0]?.fn();
    expect(h.input.ui().pendingSkillId).toBeNull();
    expect(h.input.ui().failure?.text).toBe("超时");
  });

  it("结果先到：超时计时器被取消；dispose 取消订阅", () => {
    const h = setup();
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    h.emit(started(1));
    expect(h.timers[0]?.live).toBe(false);
    h.input.dispose();
    h.input.cast("qmj_q1", { dir: null, fraction: 0 });
    h.emit(started(2));
    expect(h.input.ui().pendingSkillId).toBe("qmj_q1");
  });

  it("状态变化时通知界面刷新", () => {
    const h = setup();
    const before = h.changes();
    h.input.cast("qmj_a1", { dir: null, fraction: 0 });
    h.emit(started(1));
    expect(h.changes()).toBeGreaterThanOrEqual(before + 2);
  });
});

describe("技能输入：自己的施法被打断（P2-A02 接线）", () => {
  const outcome = (o: CastOutcome, caster = 1n, castSeq = 1) =>
    eventMsg({ event: { case: "skillResolved", value: create(SkillResolvedSchema, { castSeq, skillId: "qmj_s1", casterEntityId: caster, outcome: o, interruptReason: "stun" }) } });

  it("前摇期间被打断：在那个技能上提示被打断（等待早已在 CastStarted 时结束）", () => {
    const h = setup();
    h.input.cast("qmj_s1", { dir: null, fraction: 0 });
    h.emit(started(1));
    const before = h.changes();
    h.emit(outcome(CastOutcome.INTERRUPTED));
    expect(h.input.ui().failure).toEqual({ skillId: "qmj_s1", text: "被打断", n: 1 });
    expect(h.changes()).toBeGreaterThan(before);
  });

  it("别人的施法被打断、自己正常结算或主动取消：不提示", () => {
    const h = setup();
    h.emit(outcome(CastOutcome.INTERRUPTED, 9n));
    h.emit(outcome(CastOutcome.COMMITTED));
    h.emit(outcome(CastOutcome.CANCELLED));
    expect(h.input.ui().failure).toBeNull();
  });
});

