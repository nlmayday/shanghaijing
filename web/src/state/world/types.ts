// 世界状态层的数据形状。实体表只存服务端下发的权威数据；坐标是整数毫米，方向是千分之一度。
// 本文件不含逻辑。插值得到的位置（RenderPose）是表现层结果，不回写实体表。
import type { EntityKind } from "../../gen/shj/v1/common_types_pb";
import type { CastStarted, EffectState, LifeState, SkillDisplay, GroundArea, GroundAreaStance, GroundWarning } from "../../gen/shj/v1/world_combat_pb";
import type { CorrectionReason, ManualDisplay, MonsterRank, MoveLockReason, MoveState, SnapshotReason } from "../../gen/shj/v1/world_pb";
import type { GroundDrop, GroundDropRemoveReason, RegionBossState } from "../../gen/shj/v1/world_loot_pb";
import type { ChannelInterruptReason, ChannelKind, ChannelStarted, EscortEnd, EscortState, QuestTrack, TutorialStepUpdate } from "../../gen/shj/v1/world_progress_pb";

import type { MapViewState } from "./map-view";

export type { MapViewState } from "./map-view";

export interface PositionMm {
  readonly xMm: number;
  readonly yMm: number;
}

/** 其他玩家、怪物、木桩。自己不在实体表里，见 SelfStatus。 */
export interface WorldEntity {
  readonly id: bigint;
  readonly kind: EntityKind;
  readonly characterId: string;
  readonly name: string;
  readonly classId: string;
  readonly templateId: string;
  /** 怪物图鉴图资源 ID（EntityAppearance.art_id）；没有为空串。 */
  readonly artId: string;
  /** 服务 NPC 的 npc_id（EntityAppearance.npc_id，P2-C14）；其他实体为空串。名字与服务按它取。 */
  readonly npcId: string;
  readonly appearancePresetId: string;
  readonly realmNode: number;
  readonly position: PositionMm;
  readonly facingMdeg: number;
  readonly moveState: MoveState;
  readonly speedMmS: number;
  readonly lifeState: LifeState;
  readonly hp: number;
  readonly hpMax: number;
  readonly shieldTotal: number;
  readonly effects: readonly EffectState[];
  readonly casting: CastStarted | null;
  readonly inSafeZone: boolean;
  /** 怪物脱战回位中（EntityFlag.RETURNING，ISS-179）：可选中但免伤。 */
  readonly returning: boolean;
  /** 怪物战斗中（P2-S07g，EntityFlag.IN_COMBAT）：进入追击即置上，开始回位或死亡时清掉；玩家恒为假。 */
  readonly inCombat: boolean;
  /** 护送分身（P2-A18，EntityFlag.ESCORT）：只对护送者可见，没有血量，只画名字。 */
  readonly escort: boolean;
  /** 首领各阶段的触发血线（万分比，如 [7000, 3500]）与当前阶段（从 1 开始）；没有阶段的怪物为空与 0。 */
  readonly phaseThresholdsBps: readonly number[];
  readonly phaseIndex: number;
  /** 怪物层级（DEC-2026-124③）；玩家与木桩为 UNSPECIFIED。 */
  readonly rank: MonsterRank;
  /** 异种词缀 ID 与名称文案键（P2-C24，S07d）；没有词缀为空串。 */
  readonly affixId: string;
  readonly affixNameKey: string;
  /** 相对自己的敌我（P2-C12，EntityAppearance.stance，服务端按观察者算；关系变化时整条外观重发）；旧服务端为 UNSPECIFIED。 */
  readonly stance: GroundAreaStance;
  /** 界碑（EntityKind.WAYSTONE，P2-S07h）：world/landmarks 的 landmark_id 与名称文案键；其他实体为空串。 */
  readonly landmarkId: string;
  readonly landmarkNameKey: string;
  /** 界碑对本人是否已激活（服务端按观察者填，激活后整条外观重发）；其他实体为 false。 */
  readonly waystoneActive: boolean;
}

export interface CooldownState {
  /** 冷却结束的服务端 Unix 毫秒（绝对时刻）。 */
  readonly readyAtUnixMs: number;
  readonly totalMs: number;
}

export interface PositionCorrectionState {
  readonly position: PositionMm;
  readonly facingMdeg: number;
  readonly reason: CorrectionReason;
  readonly lastAcceptedSeq: number;
  /** 收到该纠正的服务端 tick；C06 据此判断是否是新的纠正。 */
  readonly tick: number;
  /** 纠正位置所在的权威 tick（PositionCorrection.server_tick，DEC-2026-130）；服务端没填时等于 tick。供外推用。 */
  readonly positionTick: number;
}

/** 击杀者的显示信息：玩家用名字，怪物按模板取文案。 */
export interface DeathKiller {
  readonly kind: EntityKind;
  readonly name: string;
  readonly templateId: string;
}

export interface SelfStatus {
  readonly entityId: bigint;
  readonly characterId: string;
  readonly name: string;
  readonly classId: string;
  readonly manualId: string;
  readonly realmNode: number;
  /** 最近一次服务端确认的位置（快照、复活、位置纠正）。本地预测不在这里。 */
  readonly position: PositionMm;
  readonly facingMdeg: number;
  readonly lifeState: LifeState;
  readonly respawnableAtUnixMs: number;
  readonly hp: number;
  readonly hpMax: number;
  readonly mp: number;
  readonly mpMax: number;
  readonly shieldTotal: number;
  readonly resources: ReadonlyMap<string, { readonly value: number; readonly max: number }>;
  /** 面板属性（MOVE_SPEED 等只供面板显示）。 */
  readonly stats: ReadonlyMap<string, number>;
  /** 服务端算好的有效移速（毫米/秒，含加成与上限）；本地预测只用它，不读 stats 自己算。 */
  readonly effectiveMoveSpeedMmS: number;
  readonly panelVersion: number;
  readonly cooldowns: ReadonlyMap<string, CooldownState>;
  /** 仍开着的二段释放窗口：技能 ID → 到期的服务端 Unix 毫秒（P2-C12，SelfState.recast_windows 与事件 36；到期时刻 0 即关闭、去掉）。 */
  readonly recastWindows: ReadonlyMap<string, number>;
  readonly equippedSkillIds: readonly string[];
  readonly basicAttackSkillId: string;
  readonly unlockedSkillIds: readonly string[];
  /** 功法切换的冷却到期时刻、下一次费用与是否免费（P2-A09，服务端算好）；没下发为 null。 */
  readonly manualSwitch: ManualSwitchView | null;
  /** 本门派可选的功法（P2-A09b，服务端只发本门派的）。 */
  readonly manuals: readonly ManualDisplay[];
  /** 主动槽各自的开放节点（P2-A09b），长度即槽数；没下发为空。 */
  readonly slotUnlockNodes: readonly number[];
  readonly effects: readonly EffectState[];
  readonly casting: CastStarted | null;
  readonly inCombat: boolean;
  /** 预计脱战的服务端 Unix 毫秒（P2-S07f，绝对时间戳；不在战斗中为 0）。倒计时可能比脱战事件早到 0，以 inCombat 为准。 */
  readonly leavesCombatAtUnixMs: number;
  readonly inSafeZone: boolean;
  readonly lastCorrection: PositionCorrectionState | null;
  /** 服务端下发的技能显示与指向数据，按技能 ID（DEC-2026-121、ISS-159）。 */
  readonly skills: ReadonlyMap<string, SkillDisplay>;
  /** 服务端给的移动锁定原因；空表示可以移动（DEC-2026-120①）。 */
  readonly moveLocks: readonly MoveLockReason[];
  /** 将要复活到的复活点显示名文案键；存活或服务端未给时为空串（ISS-157）。 */
  readonly respawnPointNameKey: string;
  /** 这次倒下的击杀者（死亡事件那一刻从视野里记下，之后它离开视野也还在）；环境致死、不在视野里、存活时为 null。 */
  readonly killer: DeathKiller | null;
  /** 当前境界节点的修为与突破所需（服务端下发的整数）；快照没给时为空（经验条显示“—”）。 */
  readonly cultivation: CultivationProgress | null;
  readonly lastNodeUp: NodeUp | null;
  /** 进行中与可提交的任务（B13；进世界时全量，之后由 QuestTrackerUpdate 按 questId 覆盖）。 */
  readonly quests: readonly QuestTrack[];
  /** 进行中的读条（回城、归营符、物品）；重连快照里也带（P2-C10）。 */
  readonly channel: ChannelStarted | null;
  /** 回城冷却到期的绝对时刻（服务端毫秒）；0 表示就绪。 */
  readonly recallReadyAtUnixMs: number;
  /** 自己最近一次读条的结束结果（打断或完成），供 HUD 显示打断原因；新读条开始时清空。 */
  readonly lastChannelEnd: ChannelEnd | null;
  /** 进行中的教学（P2-B15）：快照带当前一步，之后由 TutorialStepUpdate 整体替换；流程结束（不带 step）为 null。 */
  readonly tutorial: TutorialStepUpdate | null;
}

export interface ChannelEnd {
  readonly outcome: "interrupted" | "completed";
  readonly kind: ChannelKind;
  /** 打断原因；完成时为 UNSPECIFIED。 */
  readonly reason: ChannelInterruptReason;
  readonly cooldownReadyAtUnixMs: number;
  /** 结束事件所在增量的服务端时刻（毫秒）；没有冷却的打断按它短暂显示提示。站着不动时服务端不发 tick，所以不按 tick 计时。 */
  readonly atUnixMs: number;
}

/** 功法切换状态（ManualSwitchState 的数字化）：readyAtUnixMs 为 0 或不晚于此刻表示不在冷却。 */
export interface ManualSwitchView {
  readonly readyAtUnixMs: number;
  readonly nextCost: number;
  readonly nextFree: boolean;
  readonly currencyId: string;
  readonly unlockNode: number;
}

export interface CultivationProgress {
  readonly current: number;
  readonly required: number;
  /** 修为圆满、可以突破（服务端判定，B09）。 */
  readonly breakthroughReady: boolean;
  /** 当前节点名称文案键。 */
  readonly nodeNameKey: string;
  /** 突破命令此刻是否开放（服务端开关，B09 字段 6）；关着时境界页不显示突破入口。 */
  readonly breakthroughEnabled: boolean;
  /** 升到下一节点会解锁的技能 ID（B09 字段 7），境界页预告用。 */
  readonly nextUnlockIds: readonly string[];
  /** 下一节点编号（CultivationState.next_node，P2-C12b）；最后节点为 0。 */
  readonly nextNode: number;
  /** 节点内修为已满、再得修为会被封顶截掉，需突破（服务端算好的 cultivation_full，P2-B09c）；与突破入口开关无关。 */
  readonly full: boolean;
}

/** 最近一次节点提升（B09 RealmNodeChanged），供提升提示；tick 是收到时的服务端 tick。 */
export interface NodeUp {
  readonly fromNode: number;
  readonly toNode: number;
  readonly unlockIds: readonly string[];
  readonly nameKey: string;
  readonly tick: number;
  /** 提升前那一刻自己的属性面板（StatID → 值）：境界窗口的提升提示拿它和当前面板比，窗口后打开、面板后到都对。 */
  readonly statsBefore: ReadonlyMap<string, number>;
}

export type WorldPhase = "empty" | "ready";

export interface WorldState {
  readonly phase: WorldPhase;
  readonly mapId: string;
  /** 角色已发现的地图（服务端每次快照整个下发，去重排序，总含当前图）；世界地图按它画已知与云雾。 */
  readonly discoveredMapIds: readonly string[];
  readonly mapInstanceId: string;
  readonly mapContentHash: string;
  readonly snapshotReason: SnapshotReason;
  /** 世界循环频率，来自快照。 */
  readonly tickHz: number;
  /** 已应用的最新服务端 tick。 */
  readonly serverTick: number;
  /** 最近一帧 moves 被下行预算截断：远处实体位置可能滞后。 */
  readonly movesTruncated: boolean;
  readonly entities: ReadonlyMap<bigint, WorldEntity>;
  /** 只用于画面的怪物尸体：实体 ID → 移除它的 tick（服务端以 DIED 移除后留 corpseLingerMs，P2-C21）。 */
  readonly corpses: ReadonlyMap<bigint, number>;
  readonly self: SelfStatus | null;
  /** 当前地图可见的地面掉落，按 drop_id（P2-C13；快照整表替换，增量逐条新增、替换、移除）。 */
  readonly groundDrops: ReadonlyMap<string, GroundDrop>;
  /** 非技能伤害区域的地面预警（P2-C23，S07d），按 warning_id；只在生成那一刻私发，快照不带，过了生效时刻由下一批事件清掉、画的时候按时刻过滤。 */
  readonly groundWarnings: ReadonlyMap<bigint, GroundWarning>;
  /** 最近一次移除的掉落与原因（被拾取、到期、取消）；拾取提示据此区分“已被拾取”与自然到期。 */
  readonly lastDropRemoved: DropRemoved | null;
  /** 拾取距离（毫米，快照 pickup_range_mm，A13）；快照前或没下发为 0。 */
  readonly pickupRangeMm: number;
  /** 首领当前阶段，按实体（P2-A11 公开事件 BossPhaseChanged）；没切过阶段的首领没有记录。 */
  readonly bossPhases: ReadonlyMap<bigint, BossPhase>;
  /** 本人对某只首领的贡献提示（P2-A11 私发 ContributionHint，整条替换）；没收到过为 null。 */
  readonly contribution: Contribution | null;
  /** 妖王刷新窗口，按 pool_id（P2-A11：快照整表、事件逐条替换）；不带坐标，地图只显示窗口。 */
  readonly regionBossWindows: ReadonlyMap<string, RegionBossWindowView>;
  /** 能看见的持续地面区域，按 area_id（P2-C12：快照整表替换，upsert 覆盖、removed 去掉；stance 服务端按本人算）。 */
  readonly groundAreas: ReadonlyMap<bigint, GroundArea>;
  /** 本人正在进行或刚结束的护送（P2-A18 私发 EscortStateChanged，整条替换）；没有为 null，换地图实例时清掉。 */
  readonly escort: EscortView | null;
  /** 本人的地图视图（P2-S07h：快照 map_view、事件 map_view，每份完整、整体替换）；没下发为 null。 */
  readonly mapView: MapViewState | null;
}

export interface EscortView {
  readonly escortEntityId: bigint;
  readonly escortId: string;
  readonly mechanicEventId: string;
  readonly state: EscortState;
  /** 离得太远时的放弃时刻（服务端 Unix 毫秒）；在半径内为 0。 */
  readonly abandonAtUnixMs: number;
  readonly endReason: EscortEnd;
  readonly checkpointsReached: number;
  readonly checkpointCount: number;
  /** 收到这条状态的服务端时刻（Unix 毫秒）；结束提示显示多久按它算。 */
  readonly atUnixMs: number;
}

export interface BossPhase {
  readonly phaseIndex: number;
  readonly phaseId: string;
  readonly phaseCount: number;
  /** 进入这一阶段的血线（万分比）。 */
  readonly hpThresholdBps: number;
}

export interface Contribution {
  readonly monsterEntityId: bigint;
  /** 贡献达到门槛，有资格进稀有共享池。 */
  readonly eligible: boolean;
  readonly contributionBps: number;
  readonly thresholdBps: number;
}

export interface RegionBossWindowView {
  readonly poolId: string;
  readonly monsterTemplateId: string;
  readonly nameKey: string;
  readonly state: RegionBossState;
  /** RESPAWNING 时下次出现的时间窗（服务端 Unix 毫秒）；ALIVE 时为 0。 */
  readonly opensAtUnixMs: number;
  readonly closesAtUnixMs: number;
}

export interface DropRemoved {
  readonly dropId: string;
  readonly reason: GroundDropRemoveReason;
  readonly tick: number;
}

/** 表现层用的插值结果，整数毫米。 */
export interface RenderPose {
  readonly position: PositionMm;
  readonly facingMdeg: number;
  /** true 表示超出最新一帧，位置是短时外推的。 */
  readonly extrapolated: boolean;
}

export interface WorldParams {
  /** 渲染比最新服务端 tick 晚几个 tick（约两个同步间隔）。 */
  readonly interpolationDelayTicks: number;
  readonly maxExtrapolationMs: number;
  readonly maxSamplesPerEntity: number;
  /** 时钟偏移估计向上调整的平滑系数（千分比）；向下（网络变快）立即采纳。 */
  readonly clockRiseSmoothingPermille: number;
  /** 进图快照之前最多缓存多少个增量；超出时丢 tick 最小的并计数。 */
  readonly maxPendingUpdates: number;
}
