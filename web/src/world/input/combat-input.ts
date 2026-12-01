// 选怪与追击（P1-C07）：点击实体、攻击键、右键取消统一成“选中变化、移动指令、攻击意图”。
// 只产出意图：伤害、命中、距离合法性的最终判定都在服务端。
import type { EntityKind } from "../../gen/shj/v1/common_types_pb";
import type { LifeState } from "../../gen/shj/v1/world_combat_pb";
import type { PositionMm } from "../../state/world/types";

/** 选怪需要的实体字段；WorldEntity 结构上满足它。 */
export interface Targetable {
  readonly id: bigint;
  readonly kind: EntityKind;
  readonly lifeState: LifeState;
  readonly position: PositionMm;
}

export interface AttackIntent {
  readonly skillId: string;
  readonly targetEntityId: bigint;
}

export interface CombatInputConfig {
  /** 目标移动超过这个距离才重发追击路径。 */
  readonly repathDistanceMm: number;
  /** 在攻击距离内重复提交普攻的最小间隔。 */
  readonly resubmitMs: number;
  /** PC（P1-C18）：左键点怪一次即选中并追击、持续普攻；为 false 时第一次只选中、再点才追击（手机，P9）。 */
  readonly clickToAttack: boolean;
}

export interface CombatInputDeps {
  readonly config: CombatInputConfig;
  readonly entities: () => ReadonlyMap<bigint, Targetable>;
  readonly selfPosition: () => PositionMm;
  readonly isSelfBusy: () => boolean;
  readonly basicAttackSkillId: () => string;
  /** 普攻合法距离（毫米，自身到目标的中心距）。 */
  readonly attackRangeMm: (skillId: string) => number;
  readonly monsterKind: EntityKind;
  readonly aliveState: LifeState;
  readonly moveTo: (target: PositionMm) => void;
  readonly stopMove: () => void;
  readonly attack: (intent: AttackIntent) => void;
  readonly onChange: (state: CombatInputState) => void;
}

export interface CombatInputState {
  readonly selected: bigint | null;
  readonly chasing: boolean;
}

export interface CombatInput {
  /** 点到实体：怪物第一次只选中，再点同一只进入追击；其他玩家只选中。 */
  clickEntity(id: bigint): void;
  /** 攻击键：对已选中的怪物进入追击。 */
  attackKey(): void;
  /** 纯选中（目标切换按钮用）：不追击、不攻击；目标不存在或已死亡返回 false。 */
  select(id: bigint): boolean;
  /** 右键：只取消目标（含追击）。 */
  cancelTarget(): void;
  /** 玩家做了直接移动输入（摇杆、键盘、点地）：取消追击，保留选中。 */
  directMove(): void;
  tick(nowMs: number): void;
  state(): CombatInputState;
}

export function createCombatInput(deps: CombatInputDeps): CombatInput {
  let selected: bigint | null = null;
  let chasing = false;
  let goal: PositionMm | null = null;
  let lastAttackAt = Number.NEGATIVE_INFINITY;

  const snapshot = (): CombatInputState => ({ selected, chasing });
  const publish = (): void => deps.onChange(snapshot());

  const targetOf = (id: bigint | null): Targetable | null => {
    if (id === null) return null;
    const e = deps.entities().get(id);
    return e && e.lifeState === deps.aliveState ? e : null;
  };

  const startChase = (): void => {
    if (targetOf(selected)?.kind !== deps.monsterKind) return;
    chasing = true;
    goal = null;
    lastAttackAt = Number.NEGATIVE_INFINITY;
    publish();
  };

  const endChase = (stop: boolean): void => {
    if (!chasing) return;
    chasing = false;
    goal = null;
    if (stop) deps.stopMove();
  };

  const dist = (a: PositionMm, b: PositionMm): number => Math.hypot(a.xMm - b.xMm, a.yMm - b.yMm);

  const chaseStep = (e: Targetable, id: bigint, nowMs: number): void => {
    const skillId = deps.basicAttackSkillId();
    if (dist(deps.selfPosition(), e.position) <= deps.attackRangeMm(skillId)) {
      if (goal) {
        deps.stopMove();
        goal = null;
      }
      if (!deps.isSelfBusy() && nowMs - lastAttackAt >= deps.config.resubmitMs) {
        lastAttackAt = nowMs;
        deps.attack({ skillId, targetEntityId: id });
      }
      return;
    }
    if (!goal || dist(goal, e.position) > deps.config.repathDistanceMm) {
      goal = e.position;
      deps.moveTo(e.position);
    }
  };

  return {
    clickEntity(id) {
      const e = deps.entities().get(id);
      if (!e) return;
      if (selected === id && e.kind === deps.monsterKind) {
        if (!chasing) startChase();
        return;
      }
      if (selected !== id) endChase(true);
      selected = id;
      publish();
      if (deps.config.clickToAttack && e.kind === deps.monsterKind) startChase();
    },
    select(id) {
      if (!targetOf(id)) return false;
      if (selected !== id) {
        endChase(true);
        selected = id;
        publish();
      }
      return true;
    },
    attackKey: startChase,
    cancelTarget() {
      const had = selected !== null;
      endChase(true);
      selected = null;
      if (had) publish();
    },
    directMove() {
      if (!chasing) return;
      endChase(false);
      publish();
    },
    tick(nowMs) {
      if (selected === null) return;
      const e = targetOf(selected);
      if (!e) {
        // 目标死亡或离开视野：取消选中与追击。
        endChase(true);
        selected = null;
        publish();
        return;
      }
      if (chasing) chaseStep(e, selected, nowMs);
    },
    state: snapshot,
  };
}
