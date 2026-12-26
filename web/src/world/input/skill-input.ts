// 技能输入（P1-C10）：把“按下哪个技能、往哪指”整理成 SkillSubmit 意图，并维护按钮的等待与失败显示。
// 只产出意图：伤害、命中、冷却、资源与距离的最终判定都在服务端；被拒时服务端用 ErrorReply 带回请求 ID。
import { create } from "@bufbuild/protobuf";
import { CastOutcome, SkillSubmitSchema } from "../../gen/shj/v1/world_combat_pb";
import type { DownlinkMessage } from "../../net";
import type { KnownPayload } from "../../net/codec";
import type { PositionMm } from "../../state/world/types";
import type { SkillFailure } from "../../app/panels/hud/skill-types";
import type { SkillUi } from "../hud-skills";
import type { SkillDisplay } from "../skill-display";

export interface WorldAimInput {
  /** 世界坐标系（x 东、y 北）的单位方向；没有拖拽为 null。 */
  readonly dir: { readonly x: number; readonly y: number } | null;
  /** 拖拽长度占满程的比例，0 到 1；落点类技能据此取距离。 */
  readonly fraction: number;
}

export interface SkillTargetInfo {
  readonly id: bigint;
  readonly position: PositionMm;
}

export interface SkillInputDeps {
  readonly pendingTimeoutMs: number;
  readonly nextCastSeq: () => number;
  readonly send: (payload: KnownPayload) => string;
  readonly subscribeDownlink: (listener: (message: DownlinkMessage) => void) => () => void;
  readonly selfPosition: () => PositionMm;
  readonly selfFacingMdeg: () => number;
  readonly target: () => SkillTargetInfo | null;
  readonly display: (skillId: string) => SkillDisplay;
  readonly copyOfError: (code: number) => string;
  readonly timeoutText: () => string;
  readonly noTargetText: () => string;
  /** 自己的实体 ID；还没进图为 null。用来认出自己的施法被打断。 */
  readonly selfEntityId: () => bigint | null;
  /** 自己的施法在前摇里被打断时，技能按钮上的提示。 */
  readonly interruptedText: () => string;
  readonly schedule: (fn: () => void, ms: number) => () => void;
  readonly onChange: () => void;
  /**
   * 这次施放用哪一段的指向、带哪个目标（P2-C12：目标规则、默认对自己、二段释放），与技能键同一份事实（world/skill-facts.ts）。
   * 不给或返回 null：照技能显示数据与选中目标提交（旧口径）。
   */
  readonly stageFor?: (skillId: string) => SkillStage | null;
}

export interface SkillStage {
  readonly aimKind: SkillDisplay["aimKind"];
  readonly rangeM: number;
  /** 指定目标类技能带的目标（可能是自己）；缺目标为 null。 */
  readonly targetId: bigint | null;
  /** 缺目标时的细分提示（需要友方目标等）；不给用通用的没有目标。 */
  readonly blockText?: string;
}

export interface SkillInput {
  /** 玩家按下技能键；返回是否发出了意图。 */
  cast(skillId: string, aim: WorldAimInput): boolean;
  ui(): SkillUi;
  dispose(): void;
}

const MM_PER_M = 1000;
const MDEG_PER_DEG = 1000;
const MDEG_FULL = 360_000;
const HALF_TURN_DEG = 180;

/** 方向向量 → 千分之一度朝向，0 指东，逆时针，取值 [0, 360000)。 */
export function angleMdegOf(dx: number, dy: number): number {
  const deg = (Math.atan2(dy, dx) * HALF_TURN_DEG) / Math.PI;
  return (((Math.round(deg * MDEG_PER_DEG) % MDEG_FULL) + MDEG_FULL) % MDEG_FULL) % MDEG_FULL;
}

interface Pending {
  readonly seq: number;
  readonly requestId: string;
  readonly skillId: string;
  readonly cancelTimer: () => void;
}

interface SubmitFields {
  readonly targetEntityId?: bigint;
  readonly targetPosition?: { readonly xMm: number; readonly yMm: number };
  readonly facing?: { readonly angleMdeg: number };
}

export function createSkillInput(deps: SkillInputDeps): SkillInput {
  let pending: Pending | null = null;
  let failure: SkillFailure | null = null;
  let failureN = 0;
  let unsubscribe: (() => void) | null = null;

  const fail = (skillId: string, text: string): void => {
    failureN += 1;
    failure = { skillId, text, n: failureN };
  };
  const clearPending = (): void => {
    pending?.cancelTimer();
    pending = null;
  };

  /** 自己的施法被打断（P2-A02）：等待早在 CastStarted 时结束，所以不看 pending，单独认。 */
  const noteInterrupt = (m: DownlinkMessage): void => {
    const { payload } = m.envelope;
    if (payload.case !== "worldTickUpdate") return;
    const self = deps.selfEntityId();
    for (const ev of payload.value.events) {
      const body = ev.event;
      if (body.case !== "skillResolved" || body.value.outcome !== CastOutcome.INTERRUPTED) continue;
      if (self === null || body.value.casterEntityId !== self) continue;
      fail(body.value.skillId, deps.interruptedText());
      deps.onChange();
    }
  };

  const onMessage = (m: DownlinkMessage): void => {
    noteInterrupt(m);
    if (pending === null) return;
    const { payload } = m.envelope;
    if (payload.case === "error" && m.requestId === pending.requestId) {
      const { skillId } = pending;
      clearPending();
      fail(skillId, deps.copyOfError(payload.value.code));
      deps.onChange();
      return;
    }
    if (payload.case !== "worldTickUpdate") return;
    for (const ev of payload.value.events) {
      const body = ev.event;
      const seq = body.case === "castStarted" || body.case === "skillResolved" ? body.value.castSeq : 0;
      if (seq === pending.seq) {
        clearPending();
        deps.onChange();
        return;
      }
    }
  };
  unsubscribe = deps.subscribeDownlink(onMessage);

  const send = (skillId: string, fields: SubmitFields): boolean => {
    if (pending?.skillId === skillId) return false;
    clearPending();
    failure = null;
    const seq = deps.nextCastSeq();
    const requestId = deps.send({ case: "skillSubmit", value: create(SkillSubmitSchema, { castSeq: seq, skillId, ...fields }) });
    const cancelTimer = deps.schedule(() => {
      if (pending?.seq !== seq) return;
      pending = null;
      fail(skillId, deps.timeoutText());
      deps.onChange();
    }, deps.pendingTimeoutMs);
    pending = { seq, requestId, skillId, cancelTimer };
    deps.onChange();
    return true;
  };

  const facingToward = (to: PositionMm): number => {
    const from = deps.selfPosition();
    return angleMdegOf(to.xMm - from.xMm, to.yMm - from.yMm);
  };

  const fieldsFor = (d: SkillDisplay, aim: WorldAimInput): SubmitFields | null => {
    const target = deps.target();
    const from = deps.selfPosition();
    switch (d.aimKind) {
      case "target":
        return target === null ? null : { targetEntityId: target.id };
      case "direction": {
        const angleMdeg = aim.dir !== null ? angleMdegOf(aim.dir.x, aim.dir.y) : target !== null ? facingToward(target.position) : deps.selfFacingMdeg();
        return { facing: { angleMdeg } };
      }
      case "ground": {
        if (aim.dir !== null) {
          const reach = d.rangeM * MM_PER_M * Math.min(1, Math.max(0, aim.fraction));
          return { targetPosition: { xMm: Math.round(from.xMm + aim.dir.x * reach), yMm: Math.round(from.yMm + aim.dir.y * reach) } };
        }
        if (target !== null) return { targetPosition: { xMm: target.position.xMm, yMm: target.position.yMm } };
        const rad = (deps.selfFacingMdeg() / MDEG_PER_DEG) * (Math.PI / HALF_TURN_DEG);
        const reach = d.rangeM * MM_PER_M;
        return { targetPosition: { xMm: Math.round(from.xMm + Math.cos(rad) * reach), yMm: Math.round(from.yMm + Math.sin(rad) * reach) } };
      }
      default:
        return {};
    }
  };

  /** 按 stageFor 的事实提交：指定目标类带它给的目标，其余按这一段的指向与距离照旧算。 */
  const stagedFields = (d: SkillDisplay, stage: SkillStage, aim: WorldAimInput): SubmitFields | null => {
    if (stage.aimKind === "target") return stage.targetId === null ? null : { targetEntityId: stage.targetId };
    return fieldsFor({ ...d, aimKind: stage.aimKind, rangeM: stage.rangeM }, aim);
  };

  return {
    cast(skillId, aim) {
      const d = deps.display(skillId);
      const stage = deps.stageFor?.(skillId) ?? null;
      const fields = stage === null ? fieldsFor(d, aim) : stagedFields(d, stage, aim);
      if (fields === null) {
        fail(skillId, stage?.blockText ?? deps.noTargetText());
        deps.onChange();
        return false;
      }
      return send(skillId, fields);
    },
    ui: () => ({ pendingSkillId: pending?.skillId ?? null, failure }),
    dispose() {
      unsubscribe?.();
      unsubscribe = null;
      clearPending();
    },
  };
}
