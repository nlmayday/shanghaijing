// 世界装配（不含 PixiJS）：状态层 → 预测器 → 输入 → 网络意图。
// 客户端只提交意图（往哪走、对谁放什么技能），位置与伤害都以服务端为准；寻路只为生成意图，路径经边表复核后才提交。
import { create } from "@bufbuild/protobuf";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { LifeState, SkillSubmitSchema } from "../gen/shj/v1/world_combat_pb";
import type { KnownPayload } from "../net/codec";
import type { WorldStore } from "../state/world";
import type { PositionMm } from "../state/world/types";
import combatConfig from "./input/combat-config.json";
import { createCombatInput, type CombatInput, type CombatInputState } from "./input/combat-input";
import { createMoveInput, type MoveInput, type MoveIntent } from "./input/move-input";
import type { NavGrid } from "./movement/navgrid";
import protoConfig from "./data/proto-config.json";
import {
  bindPredictor,
  createPredictor,
  DEFAULT_PREDICT_CONFIG,
  toPayload,
  verifyPath,
  type BakedMap,
  type CorrectionRecord,
  type Predictor,
} from "./predict";

export type ControllerNotice = "unreachable" | "path-failed";

export interface WorldControllerDeps {
  readonly store: WorldStore;
  readonly bake: BakedMap;
  readonly nav: NavGrid;
  readonly sendIntent: (payload: KnownPayload) => void;
  readonly now: () => number;
  readonly notify: (notice: ControllerNotice) => void;
  readonly onCombatChange: (state: CombatInputState) => void;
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
  frame(dtMs: number, nowMs: number): void;
  selfView(nowMs: number): SelfView | null;
  corrections(): readonly CorrectionRecord[];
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
      const waypoints = path.map((p) => ({ xMm: Math.round(p.x * MM_PER_M), yMm: Math.round(p.y * MM_PER_M) }));
      if (!verifyPath(deps.bake, from, waypoints)) return false;
      predictor.apply({ kind: "path", waypoints }, deps.now());
      return true;
    },
  };
}

export function createWorldController(deps: WorldControllerDeps): WorldController {
  const { store } = deps;
  let castSeq = 0;
  let lastTarget: { x: number; y: number } | null = null;
  let replans = 0;

  const predictor: Predictor = createPredictor({
    map: deps.bake,
    config: DEFAULT_PREDICT_CONFIG,
    send: (m) => deps.sendIntent(toPayload(m)),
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
    }
  }

  function onMoveIntent(intent: MoveIntent): void {
    const now = deps.now();
    if (intent.kind === "target") {
      replans = 0;
      plan(intent.x, intent.y);
      return;
    }
    lastTarget = null;
    if (intent.kind === "direction") predictor.apply({ kind: "direction", dx: intent.dx, dy: intent.dy }, now);
    else predictor.apply({ kind: "stop" }, now);
  }

  function onPredictNotice(n: "arrived" | "blocked"): void {
    if (n === "arrived") {
      lastTarget = null;
      replans = 0;
      moveInput.clearTarget();
      return;
    }
    // 路径被边表挡住：重算，连续失败到上限就停下并提示。
    replans += 1;
    if (lastTarget && replans < protoConfig.pathing.maxReplans) {
      plan(lastTarget.x, lastTarget.y);
      return;
    }
    lastTarget = null;
    replans = 0;
    moveInput.clearTarget();
    deps.notify("path-failed");
  }

  const combat = createCombatInput({
    config: combatConfig,
    entities: () => store.get().entities,
    selfPosition: (): PositionMm => predictor.view(deps.now()).position,
    isSelfBusy: () => store.get().self?.casting != null,
    basicAttackSkillId: () => store.get().self?.basicAttackSkillId ?? "",
    attackRangeMm: () => combatConfig.placeholderAttackRangeMm,
    monsterKind: EntityKind.MONSTER,
    aliveState: LifeState.ALIVE,
    moveTo: (p) => plan(p.xMm / MM_PER_M, p.yMm / MM_PER_M),
    stopMove: () => predictor.apply({ kind: "stop" }, deps.now()),
    attack: (intent) => {
      if (intent.skillId === "") return;
      castSeq = (castSeq + 1) >>> 0;
      deps.sendIntent({
        case: "skillSubmit",
        value: create(SkillSubmitSchema, { castSeq, skillId: intent.skillId, targetEntityId: intent.targetEntityId }),
      });
    },
    onChange: deps.onCombatChange,
  });

  return {
    moveInput,
    combat,
    frame(dtMs, nowMs) {
      predictor.tick(dtMs, nowMs);
      combat.tick(nowMs);
    },
    selfView(nowMs) {
      if (!store.get().self) return null;
      const v = predictor.view(nowMs);
      return { x: v.position.xMm / MM_PER_M, y: v.position.yMm / MM_PER_M, facingMdeg: v.facingMdeg };
    },
    corrections: () => predictor.corrections(),
    destroy: unbindPredictor,
  };
}
