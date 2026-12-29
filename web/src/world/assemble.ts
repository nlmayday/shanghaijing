// 世界装配（不含 PixiJS）：状态层 → 预测器 → 输入 → 网络意图。
// 客户端只提交意图（往哪走、对谁放什么技能），位置与伤害都以服务端为准；寻路只为生成意图，路径经边表复核后才提交。
import { create } from "@bufbuild/protobuf";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { AutoAttackSchema, AutoAttackStopReason, LifeState } from "../gen/shj/v1/world_combat_pb";
import type { DownlinkMessage } from "../net";
import type { KnownPayload } from "../net/codec";
import type { WorldStore } from "../state/world";
import type { PositionMm } from "../state/world/types";
import combatConfig from "./input/combat-config.json";
import { createCombatInput, type CombatInput, type CombatInputState } from "./input/combat-input";
import { createSkillInput, type SkillInput } from "./input/skill-input";
import { attackRangeMmOf, skillDisplayOf } from "./skill-display";
import { skillStageOf } from "./hud-skills";
import { skillErrorText } from "./skill-failure";
import { lookupCopy } from "../i18n";
import { createMoveInput, type MoveInput, type MoveIntent } from "./input/move-input";
import type { NavGrid } from "./movement/navgrid";
import protoConfig from "./data/proto-config.json";
import {
  bindPredictor,
  createPredictor,
  DEFAULT_PREDICT_CONFIG,
  simplifyPath,
  toPayload,
  verifyPath,
  type BakedMap,
  type CorrectionRecord,
  type SendRecord,
  type Predictor,
} from "./predict";

/** 打断原因：玩家移动输入，或追击接管移动、停步。 */
export type WalkInterruptCause = "input" | "combat";

export type ControllerNotice = "unreachable" | "path-failed" | "target-too-far";

export interface WorldControllerDeps {
  readonly store: WorldStore;
  readonly bake: BakedMap;
  readonly nav: NavGrid;
  readonly sendIntent: (payload: KnownPayload) => string;
  /** 纠偏阈值（毫米），取握手下发值；没有握手为 null（WorldFeed.correctionThresholdMm）。 */
  readonly correctionThresholdMm: () => number | null;
  /** 折线移动意图的路点数上限，取握手下发值（WorldFeed.pathMaxPoints）；0 表示不限。 */
  readonly pathMaxPoints: () => number;
  /** 订阅下行，技能输入据此结束等待、识别被拒；没有下行的数据源可不传。 */
  readonly subscribeDownlink?: (listener: (message: DownlinkMessage) => void) => () => void;
  readonly now: () => number;
  readonly notify: (notice: ControllerNotice) => void;
  readonly onCombatChange: (state: CombatInputState) => void;
  /** 一段寻路走路结束：arrived 到达，failed 被挡且重算到上限后停下（NPC 交互据此再发打开请求，P2-C14）。 */
  /** walkTo 发起的走路结束：到达、走不过去、途中被手动移动打断；replans 是这段走路里的重算次数。 */
  readonly onWalkEnd?: (reason: "arrived" | "failed" | "interrupted", replans: number, cause?: WalkInterruptCause) => void;
  /** 玩家自己移动（方向键、点地面、按住鼠标）；打完自动续走据此取消。 */
  readonly onPlayerMove?: () => void;
  /** 点地不可达时点下的世界坐标（米），世界层在落点画红叉（手感裁定⑦）。 */
  readonly onUnreachable?: (x: number, y: number) => void;
}

export interface SelfView {
  /** 米。 */
  readonly x: number;
  readonly y: number;
  readonly facingMdeg: number;
}

export interface WorldController {
  readonly moveInput: MoveInput;
  readonly combat: CombatInput;
  /** 技能键（门派主动）的施放意图与等待、被拒状态。 */
  readonly skills: SkillInput;
  /** 沿点地移动的同一条路走向某点（毫米）；走不过去返回 false，不提示。 */
  walkTo(target: PositionMm): boolean;
  frame(dtMs: number, nowMs: number): void;
  selfView(nowMs: number): SelfView | null;
  corrections(): readonly CorrectionRecord[];
  /** 最近发出的移动消息（诊断读数）。 */
  sends(): readonly SendRecord[];
  /**
   * 换图时马上停掉（town01 2026-12-17 过门坐标 bug）：之后不再发任何意图，丢弃在途路径、不再推进预测。
   * 新图的会话建好之前旧会话还在跑帧，不停的话会按旧图坐标继续重发点地路径，服务端在新图上照着走。
   */
  halt(): void;
  destroy(): void;
}

const MM_PER_M = 1000;

interface PathPlanner {
  /** 规划并提交到预测器；不可达返回 false。 */
  moveTo(xM: number, yM: number): boolean;
}

function createPathPlanner(deps: WorldControllerDeps, predictor: Predictor): PathPlanner {
  return {
    moveTo(xM, yM) {
      const from = predictor.view(deps.now()).position;
      const path = deps.nav.findPath({ x: from.xMm / MM_PER_M, y: from.yMm / MM_PER_M }, { x: xM, y: yM });
      if (!path || path.length === 0) return false;
      const raw = path.map((p) => ({ xMm: Math.round(p.x * MM_PER_M), yMm: Math.round(p.y * MM_PER_M) }));
      // 提交前拉直并去掉共线点（DEC-2026-129 补充）；分段由预测器按握手下发的上限处理。
      const waypoints = simplifyPath(deps.bake, from, raw, DEFAULT_PREDICT_CONFIG.collinearEpsMm);
      if (waypoints.length === 0 || !verifyPath(deps.bake, from, waypoints)) return false;
      predictor.apply({ kind: "path", waypoints }, deps.now());
      return true;
    },
  };
}

export function createWorldController(deps: WorldControllerDeps): WorldController {
  const { store } = deps;
  /** 换图后停用（halt）：这个会话不再向服务端发任何东西。 */
  let halted = false;
  const sendIntent = (payload: KnownPayload): string => (halted ? "" : deps.sendIntent(payload));
  let castSeq = 0;
  /** 普攻与技能键共用的施法序号源：按连接递增，服务端丢弃旧序号。 */
  const nextCastSeq = (): number => {
    castSeq = (castSeq + 1) >>> 0;
    return castSeq;
  };
  let lastTarget: { x: number; y: number } | null = null;
  let replans = 0;
  /** 在途的走路是 walkTo 发起的（走向 NPC、任务导航）；只有它结束时才通知 onWalkEnd。 */
  let routed = false;
  /** walkTo 的走路结束：通知一次并清掉标记。 */
  const endRoute = (reason: "arrived" | "failed" | "interrupted", cause?: WalkInterruptCause): void => {
    if (!routed) return;
    routed = false;
    if (cause === undefined) deps.onWalkEnd?.(reason, replans);
    else deps.onWalkEnd?.(reason, replans, cause);
  };

  const predictor: Predictor = createPredictor({
    map: deps.bake,
    config: DEFAULT_PREDICT_CONFIG,
    correctionThresholdMm: deps.correctionThresholdMm,
    pathMaxPoints: deps.pathMaxPoints,
    send: (m) => sendIntent(toPayload(m)),
    notify: (n) => onPredictNotice(n),
  });
  const planner = createPathPlanner(deps, predictor);
  const unbindPredictor = bindPredictor(store, predictor, deps.now);

  const moveInput = createMoveInput({ now: deps.now, emit: (i) => onMoveIntent(i) });

  function plan(x: number, y: number): void {
    lastTarget = { x, y };
    if (!planner.moveTo(x, y)) {
      lastTarget = null;
      moveInput.clearTarget();
      deps.notify("unreachable");
      deps.onUnreachable?.(x, y);
    }
  }

  function onMoveIntent(intent: MoveIntent): void {
    const now = deps.now();
    if (intent.kind !== "stop") deps.onPlayerMove?.();
    if (intent.kind !== "stop" || intent.reason !== "lost-focus") endRoute("interrupted", "input");
    if (intent.kind === "target") {
      replans = 0;
      plan(intent.x, intent.y);
      return;
    }
    lastTarget = null;
    if (intent.kind === "direction") predictor.apply({ kind: "direction", dx: intent.dx, dy: intent.dy }, now);
    else {
      predictor.apply({ kind: "stop" }, now);
      if (intent.reason === "lost-focus") flushLostFocus();
    }
  }

  /** 失焦停步：切后台后没有帧，不能等 tick；闸门未到就用定时器到点再发（同一道发包闸门）。 */
  function flushLostFocus(): void {
    const wait = predictor.flushNow(deps.now());
    if (wait > 0) setTimeout(flushLostFocus, wait);
  }

  function onPredictNotice(n: "arrived" | "blocked"): void {
    if (n === "arrived") {
      lastTarget = null;
      moveInput.clearTarget();
      endRoute("arrived");
      replans = 0;
      return;
    }
    // 路径被边表挡住：重算，连续失败到上限就停下并提示。
    replans += 1;
    if (lastTarget && replans < protoConfig.pathing.maxReplans) {
      plan(lastTarget.x, lastTarget.y);
      return;
    }
    lastTarget = null;
    moveInput.clearTarget();
    deps.notify("path-failed");
    endRoute("failed");
    replans = 0;
  }

  const combat = createCombatInput({
    config: combatConfig,
    entities: () => store.get().entities,
    selfPosition: (): PositionMm => predictor.view(deps.now()).position,
    basicAttackSkillId: () => store.get().self?.basicAttackSkillId ?? "",
    attackRangeMm: (skillId) => attackRangeMmOf(store.get().self, skillId),
    monsterKind: EntityKind.MONSTER,
    npcKind: EntityKind.NPC,
    aliveState: LifeState.ALIVE,
    // 追击接管移动或停步：在途的 walkTo（走向 NPC、任务导航）就此结束，报 interrupted；否则任务追踪一直停在“寻路中”
    // （2026-12-29 试玩脚本实跑：寻路途中被怪打、自动选中追击，打死后停在原地）。
    moveTo: (p) => {
      endRoute("interrupted", "combat");
      plan(p.xMm / MM_PER_M, p.yMm / MM_PER_M);
    },
    stopMove: () => {
      endRoute("interrupted", "combat");
      predictor.apply({ kind: "stop" }, deps.now());
    },
    // 持续普攻（P1-S07）：服务端按攻速出手、按冷却节奏，客户端只开关。
    attack: (intent) => {
      if (intent.skillId === "") return;
      sendIntent({ case: "autoAttack", value: create(AutoAttackSchema, { targetEntityId: intent.targetEntityId, on: true }) });
    },
    stopAttack: () => {
      sendIntent({ case: "autoAttack", value: create(AutoAttackSchema, { targetEntityId: 0n, on: false }) });
    },
    onChange: deps.onCombatChange,
    notify: deps.notify,
  });

  const skills = createSkillInput({
    pendingTimeoutMs: combatConfig.skillPendingTimeoutMs,
    nextCastSeq,
    send: (p) => sendIntent(p),
    subscribeDownlink: (l) => deps.subscribeDownlink?.(l) ?? (() => undefined),
    selfPosition: (): PositionMm => predictor.view(deps.now()).position,
    selfFacingMdeg: () => predictor.view(deps.now()).facingMdeg,
    target: () => {
      const id = combat.state().selected;
      const e = id === null ? undefined : store.get().entities.get(id);
      return e === undefined ? null : { id: e.id, position: e.position };
    },
    display: (skillId) => skillDisplayOf(store.get().self, skillId),
    stageFor: (skillId) => {
      const at = predictor.view(deps.now()).position;
      return skillStageOf(store.get(), { selected: combat.state().selected, self: { x: at.xMm / MM_PER_M, y: at.yMm / MM_PER_M }, serverUnixMs: store.serverUnixMs(deps.now()) }, skillId);
    },
    copyOfError: skillErrorText,
    timeoutText: () => lookupCopy("loc.err.timeout"),
    noTargetText: () => lookupCopy("loc.err.skill_invalid_target"),
    selfEntityId: () => store.get().self?.entityId ?? null,
    interruptedText: () => lookupCopy("loc.ui.world.cast_interrupted"),
    schedule: (fn, ms) => {
      const id = setTimeout(fn, ms);
      return () => clearTimeout(id);
    },
    onChange: () => deps.onCombatChange(combat.state()),
  });

  // 服务端停止持续普攻（只发本人）：因移动停止则追击照常、回到射程再开启；其他原因结束追击。
  const offAutoAttack =
    deps.subscribeDownlink?.((m) => {
      const { payload } = m.envelope;
      if (payload.case !== "worldTickUpdate") return;
      for (const ev of payload.value.events) {
        if (ev.event.case !== "autoAttackStopped") continue;
        combat.autoAttackStopped(ev.event.value.reason === AutoAttackStopReason.MOVED ? "moved" : "ended");
      }
    }) ?? (() => undefined);

  return {
    moveInput,
    combat,
    skills,
    walkTo(target) {
      const x = target.xMm / MM_PER_M;
      const y = target.yMm / MM_PER_M;
      replans = 0;
      if (!planner.moveTo(x, y)) return false;
      lastTarget = { x, y };
      routed = true;
      return true;
    },
    frame(dtMs, nowMs) {
      if (halted) return;
      predictor.tick(dtMs, nowMs);
      combat.tick(nowMs);
    },
    selfView(nowMs) {
      if (!store.get().self) return null;
      const v = predictor.view(nowMs);
      return { x: v.position.xMm / MM_PER_M, y: v.position.yMm / MM_PER_M, facingMdeg: v.facingMdeg };
    },
    corrections: () => predictor.corrections(),
    sends: () => predictor.sends(),
    halt() {
      if (halted) return;
      halted = true;
      routed = false;
      lastTarget = null;
      replans = 0;
      moveInput.clearTarget();
      const v = predictor.view(deps.now());
      predictor.reset(v.position, v.facingMdeg);
    },
    destroy() {
      skills.dispose();
      unbindPredictor();
      offAutoAttack();
    },
  };
}
