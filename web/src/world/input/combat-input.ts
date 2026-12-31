// 选怪与追击（P1-C07）：点击实体、攻击键、右键取消统一成“选中变化、移动指令、攻击意图”。
// 只产出意图：伤害、命中、距离合法性的最终判定都在服务端。
// P1-S07 起普攻是服务端持续普攻：客户端走进射程后开启一次（attack），服务端按攻速出手；
// 客户端任何移动都会让服务端以 MOVED 停止，所以走近后回到射程要重新开启；其他停止原因结束追击。
import type { EntityKind } from "../../gen/shj/v1/common_types_pb";
import type { LifeState } from "../../gen/shj/v1/world_combat_pb";
import type { PositionMm } from "../../state/world/types";

/** 选怪需要的实体字段；WorldEntity 结构上满足它。 */
export interface Targetable {
  readonly id: bigint;
  readonly kind: EntityKind;
  readonly lifeState: LifeState;
  readonly position: PositionMm;
  /** 怪物脱战回位中（服务端 ENTITY_FLAG_RETURNING）：不追、不打，已在追的停下（ISS-359）。 */
  readonly returning?: boolean;
}

/** 追击自己停下时给玩家的提示。 */
export type CombatNotice = "target-too-far";

export interface AttackIntent {
  readonly skillId: string;
  readonly targetEntityId: bigint;
}

export interface CombatInputConfig {
  /** 目标移动超过这个距离才重发追击路径。 */
  readonly repathDistanceMm: number;
  /** PC（P1-C18）：左键点怪一次即选中并追击、持续普攻；为 false 时第一次只选中、再点才追击（手机，P9）。 */
  readonly clickToAttack: boolean;
  /** 一段自动追击（含走近再放）自己最多走这么远，超出停下并提示目标太远；走进射程后重新计（ISS-359）。 */
  readonly autoChaseMaxMm: number;
}

export interface CombatInputDeps {
  readonly config: CombatInputConfig;
  readonly entities: () => ReadonlyMap<bigint, Targetable>;
  readonly selfPosition: () => PositionMm;
  readonly basicAttackSkillId: () => string;
  /** 普攻合法距离（毫米，自身到目标的中心距）。 */
  readonly attackRangeMm: (skillId: string) => number;
  readonly monsterKind: EntityKind;
  /** 服务 NPC：不能选为目标（点它走 NPC 交互，P2-C14）。 */
  readonly npcKind: EntityKind;
  readonly aliveState: LifeState;
  readonly moveTo: (target: PositionMm) => void;
  readonly stopMove: () => void;
  /** 开启持续普攻（P1-S07 AutoAttack on）。 */
  readonly attack: (intent: AttackIntent) => void;
  /** 关闭持续普攻（AutoAttack off）。 */
  readonly stopAttack: () => void;
  readonly onChange: (state: CombatInputState) => void;
  readonly notify: (notice: CombatNotice) => void;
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
  /**
   * 被打时自动选中打自己的怪（手感裁定①）：玩家按 Esc 真的取消过目标之后不自动选，直到玩家自己再点怪、按攻击、
   * 按 Tab 或走近放技能（总指挥 2026-12-31：Esc 后人原地站住）。选上返回 true。
   */
  selectAttacker(id: bigint): boolean;
  /** 右键：只取消目标（含追击）。 */
  /** 取消目标；返回有没有真的取消（没有目标时为 false，调用方据此打开系统菜单）。 */
  cancelTarget(): boolean;
  /** 玩家做了直接移动输入（摇杆、键盘、点地）：取消追击，保留选中。 */
  directMove(): void;
  /**
   * 方向键（摇杆）全部松开（总指挥 2026-12-26）：按下前在追击、目标还在、还是怪、期间没有换目标或取消，就恢复追击与自动攻击。
   * 点地移动没有“松开”，不调用。
   */
  directMoveEnd(): void;
  /** 服务端停止了持续普攻：moved 表示因自己移动（追击中照常，回到射程再开启）；ended 表示目标死亡、无效、取消、切换或自己倒下。 */
  autoAttackStopped(reason: "moved" | "ended"): void;
  /**
   * 走近再放（总指挥 2026-12-26 手感裁定①）：选中的是怪且在 rangeMm 内立即调用 cast（now）；在外先走近，
   * 进入 rangeMm 那一帧停步再调用一次（approach）；没有选中怪返回 none，由调用方照常放。手动移动取消这次施放。
   */
  approachThen(rangeMm: number, cast: () => void): "now" | "approach" | "none";
  tick(nowMs: number): void;
  state(): CombatInputState;
}

export function createCombatInput(deps: CombatInputDeps): CombatInput {
  let selected: bigint | null = null;
  let chasing = false;
  let goal: PositionMm | null = null;
  /** 已开启持续普攻、服务端还没停止。 */
  let engaged = false;
  /** 走近再放：进入 rangeMm 后施放一次；resume 为施放后是否接着追击普攻。 */
  let pendingCast: { readonly rangeMm: number; readonly cast: () => void; readonly resume: boolean } | null = null;
  /** 方向键打断追击时的目标；松开后对它恢复。换目标、取消、目标消失时清掉。 */
  let resumeTarget: bigint | null = null;
  /** 这一段自动追击自己已经走了多远（毫米）与上一次的位置；进入射程、开始新的追击时清零。 */
  let leg = { traveledMm: 0, last: null as PositionMm | null };
  /** 玩家按 Esc 取消过目标：被打时先不自动选中，等玩家下一次自己的战斗操作。 */
  let autoTargetHeld = false;

  const snapshot = (): CombatInputState => ({ selected, chasing });
  const publish = (): void => deps.onChange(snapshot());

  const targetOf = (id: bigint | null): Targetable | null => {
    if (id === null) return null;
    const e = deps.entities().get(id);
    return e && e.lifeState === deps.aliveState && e.kind !== deps.npcKind ? e : null;
  };

  const chaseable = (e: Targetable | null): e is Targetable => e !== null && e.kind === deps.monsterKind && e.returning !== true;
  const resetLeg = (): void => {
    leg = { traveledMm: 0, last: null };
  };

  const startChase = (): void => {
    if (!chaseable(targetOf(selected))) return;
    chasing = true;
    goal = null;
    engaged = false;
    resetLeg();
    publish();
  };

  const endChase = (stop: boolean): void => {
    pendingCast = null;
    resumeTarget = null;
    if (!chasing) return;
    chasing = false;
    goal = null;
    if (engaged) deps.stopAttack();
    engaged = false;
    if (stop) deps.stopMove();
  };

  const dist = (a: PositionMm, b: PositionMm): number => Math.hypot(a.xMm - b.xMm, a.yMm - b.yMm);

  /** 记这一段追击自己走的路；超过上限返回 true。 */
  const overLeg = (): boolean => {
    const at = deps.selfPosition();
    if (leg.last !== null) leg = { traveledMm: leg.traveledMm + dist(leg.last, at), last: at };
    else leg = { traveledMm: 0, last: at };
    return leg.traveledMm > deps.config.autoChaseMaxMm;
  };

  /** 走近再放的一步：到了技能射程就停步施放，按 resume 决定接着追击普攻还是结束。 */
  const castStep = (e: Targetable, p: NonNullable<typeof pendingCast>): void => {
    if (dist(deps.selfPosition(), e.position) > p.rangeMm) {
      if (!goal || dist(goal, e.position) > deps.config.repathDistanceMm) {
        goal = e.position;
        deps.moveTo(e.position);
      }
      return;
    }
    pendingCast = null;
    resetLeg();
    if (goal) {
      deps.stopMove();
      goal = null;
    }
    p.cast();
    if (!p.resume) {
      chasing = false;
      publish();
    }
  };

  const chaseStep = (e: Targetable, id: bigint): void => {
    if (pendingCast !== null) {
      castStep(e, pendingCast);
      return;
    }
    const skillId = deps.basicAttackSkillId();
    if (dist(deps.selfPosition(), e.position) <= deps.attackRangeMm(skillId)) {
      resetLeg();
      if (goal) {
        deps.stopMove();
        goal = null;
      }
      if (!engaged) {
        engaged = true;
        deps.attack({ skillId, targetEntityId: id });
      }
      return;
    }
    if (!goal || dist(goal, e.position) > deps.config.repathDistanceMm) {
      goal = e.position;
      // 自己一动，服务端就以 MOVED 停止持续普攻；回到射程后重新开启。
      engaged = false;
      deps.moveTo(e.position);
    }
  };

  const selectQuietly = (id: bigint): boolean => {
    if (!targetOf(id)) return false;
    if (selected !== id) {
      endChase(true);
      selected = id;
      publish();
    }
    return true;
  };

  const approach = (rangeMm: number, cast: () => void): "now" | "approach" | "none" => {
    const e = targetOf(selected);
    if (!chaseable(e)) return "none";
    if (dist(deps.selfPosition(), e.position) <= rangeMm) {
      cast();
      return "now";
    }
    const resume = chasing;
    if (engaged) deps.stopAttack();
    engaged = false;
    chasing = true;
    goal = null;
    resetLeg();
    pendingCast = { rangeMm, cast, resume };
    publish();
    return "approach";
  };

  return {
    clickEntity(id) {
      autoTargetHeld = false;
      const e = deps.entities().get(id);
      if (!e || e.kind === deps.npcKind) return;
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
      autoTargetHeld = false;
      return selectQuietly(id);
    },
    selectAttacker(id) {
      if (autoTargetHeld) return false;
      return selectQuietly(id);
    },
    attackKey() {
      autoTargetHeld = false;
      startChase();
    },
    approachThen(rangeMm, cast) {
      autoTargetHeld = false;
      return approach(rangeMm, cast);
    },
    cancelTarget() {
      const had = selected !== null;
      endChase(true);
      selected = null;
      if (had) {
        autoTargetHeld = true;
        publish();
      }
      return had;
    },
    directMove() {
      if (!chasing) return;
      const target = selected;
      endChase(false);
      resumeTarget = target;
      publish();
    },
    directMoveEnd() {
      const target = resumeTarget;
      resumeTarget = null;
      if (target === null || target !== selected || chasing) return;
      startChase();
    },
    tick() {
      if (selected === null) return;
      const e = targetOf(selected);
      if (!e) {
        // 目标死亡或离开视野：取消选中与追击。
        endChase(true);
        selected = null;
        publish();
        return;
      }
      if (!chasing) return;
      if (e.returning === true) {
        // 怪物脱战回位（ISS-359）：停下普攻与追击，保留选中；回位结束后不自动恢复，要玩家再按攻击。
        endChase(true);
        publish();
        return;
      }
      if (overLeg()) {
        endChase(true);
        publish();
        deps.notify("target-too-far");
        return;
      }
      chaseStep(e, selected);
    },
    autoAttackStopped(reason) {
      engaged = false;
      if (reason === "ended" && chasing) {
        chasing = false;
        goal = null;
        publish();
      }
    },
    state: snapshot,
  };
}
