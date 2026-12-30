import type { StatusCategory } from "../../../gen/shj/v1/world_combat_pb";
// HUD 的展示数据（P1-C09）。全是普通数据：由世界侧从状态层取出后交给 HUD，HUD 自己不引用状态层、协议与 PixiJS，
// 这样 HUD 分包不会把世界模块拖进来。位置单位是米，生命等数值是服务端下发的原值。
import type { ReactElement, ReactNode } from "react";
import type { ResourceId } from "../../../assets/manifest";
import { EMPTY_SKILL_BAR, type HudSkillBar } from "./skill-types";

/** 位图图标由世界页注入：HUD 分包自己不引用资源加载器（见 world/hud-icon.tsx）。 */
/** fallback：图没到（加载中、清单里没有、失败）时画的内容；不给时画资源 ID 的域前缀。 */
export type HudIconRenderer = (id: ResourceId, label: string, fallback?: ReactNode) => ReactElement;

/** 正常、弱网（延迟过高）、重连中（自动重连进行中）、已断开（已放弃、被顶号、登录失效等）。 */
export type NetLevel = "ok" | "weak" | "reconnecting" | "down";

/** 连接被服务端终止、必须回登录页的原因：被其他设备顶号；会话失效；同一会话在另一个窗口连接（连接被新连接取代）。 */
export type HudLost = "taken-over" | "session-ended" | "other-window";

export interface HudLink {
  /** 最近一次心跳往返时延（毫秒）；没有测到为空。 */
  readonly rttMs: number | null;
  /** 当前连续重连次数；在线时为 0。 */
  readonly attempt: number;
  readonly lost: HudLost | null;
  /** 自动重连已放弃，可由玩家手动重试。 */
  readonly canRetry: boolean;
  /** 服务端已部署新版本、本页还是旧脚本（重连后构建号变了），提示玩家刷新。 */
  readonly newBuild?: boolean;
}

/** 死亡界面（UI-HUD-006）的展示数据：只有服务端下发的时刻与结果，客户端不算复活规则。 */
export interface HudDeath {
  /** 离可复活还剩的整秒数（向上取整）；0 表示可以点复活。 */
  readonly remainingSec: number;
  /** 服务端已放行复活（状态为可复活且到时）。 */
  readonly canRespawn: boolean;
  /** 复活请求已发出，等服务端结果。 */
  readonly pending: boolean;
  /** 上一次复活请求失败的原因（已是玩家文案）；没有失败为空。 */
  readonly failure: string | null;
  /** 复活点显示名的文案键（服务端下发，ISS-157）；空串时显示通用的“就近复活点”。 */
  readonly pointNameKey: string;
  /** 击杀者（死亡画面写“被某某击倒”）；环境致死或不知道时为 null。 */
  readonly killer: Pick<HudTarget, "kind" | "name" | "templateId"> | null;
}

export interface HudStatus {
  /** 状态 ID（skill/status 表行 id）；图标按资源 ID 规则取。 */
  readonly statusId: string;
  readonly stacks: number;
  /** 有害状态（P2-S07g 的分类：控制、减速、禁疗、持续伤害、印记、属性减益等）；增益与未知分类不带。 */
  readonly harmful?: boolean;
  /** 状态分类（EffectState.category）；未分类不带。提示框写效果类别。 */
  readonly category?: StatusCategory;
  /** 有时限的剩余时间：remainingS 剩余秒数（向上取整），fraction 剩余占总时长的比例（转圈遮罩）。无时限或服务端时刻未知时不带。 */
  readonly timer?: { readonly remainingS: number; readonly fraction: number };
  /** 自己施加的（目标身上的状态，来源实体是自己）；边框加亮。 */
  readonly mine?: boolean;
}

export interface HudSelf {
  readonly name: string;
  /** 门派 ID（qmj、zyw、bcd、wly），头像圈的门派色与徽字按它取。 */
  readonly classId: string;
  readonly realmNode: number;
  readonly hp: number;
  readonly hpMax: number;
  readonly mp: number;
  readonly mpMax: number;
  readonly shield: number;
  readonly alive: boolean;
  readonly inSafeZone: boolean;
  readonly statuses: readonly HudStatus[];
  /** 战斗中（P2-S07f）：离预计脱战还有几秒（向上取整，不小于 0）；不在战斗中不给。 */
  readonly combat?: { readonly leavesInS: number };
}

export type HudTargetKind = "monster" | "player" | "dummy";

/** 目标框显示的怪物层级（DEC-2026-124③）；三种普通（近战、远程、重甲）都显示为普通。 */
export type HudRank = "normal" | "rare" | "elite" | "cave_boss" | "region_boss" | "team_boss";

export interface HudBoss {
  /** 当前阶段（从 1 开始）与阶段总数；还没收到过阶段信息时为 null。 */
  readonly phaseIndex: number | null;
  readonly phaseCount: number | null;
  /** 各阶段的触发血线（万分比，降序，如 [7000, 3500]），首领条在这些位置画刻度；没有阶段为空。 */
  readonly thresholdsBps: readonly number[];
  /** 正在施放的技能；没在施放为 null。 */
  readonly castingSkillId: string | null;
  /** 本人对这只首领的贡献（万分比）与门槛、是否达标；没参战为 null。 */
  readonly contribution: { readonly bps: number; readonly thresholdBps: number; readonly eligible: boolean } | null;
}

/** 首领条（P2-C15）：附近战斗中的首领，与选中目标无关。 */
export interface HudBossBar {
  readonly id: string;
  readonly name: string;
  readonly templateId: string;
  readonly hp: number;
  readonly hpMax: number;
  readonly boss: HudBoss;
}

export interface HudTarget {
  readonly id: string;
  readonly kind: HudTargetKind;
  readonly name: string;
  /** 怪物模板 ID；玩家与木桩为空。 */
  readonly templateId: string;
  /** 怪物图鉴图资源 ID（服务端随外观下发）；没有为空串，头像走 CSS 兜底。 */
  readonly artId: string;
  /** 玩家的门派 ID（头像用门派立绘）；怪物与木桩为空。 */
  readonly classId: string;
  readonly hp: number;
  readonly hpMax: number;
  readonly shield: number;
  /** 离自己的距离，米，保留一位小数。 */
  readonly distanceM: number;
  readonly statuses: readonly HudStatus[];
  /** 怪物层级；玩家、木桩与服务端未给时为空。 */
  readonly rank: HudRank | null;
  /** 异种词缀名称文案键（P2-C24）；没有为空串，可不给。 */
  readonly affixNameKey?: string;
  /** 怪物脱战回位中（服务端状态位）：回位期间免伤。 */
  readonly returning: boolean;
}

export interface HudDot {
  readonly x: number;
  readonly y: number;
  readonly kind: "player" | "monster";
}

/** 小地图与区域地图上的地点标记（P2-C10）：营地、界碑、区域出入口、任务目标、复活点。位置是米。 */
export const HUD_MAP_MARK_KINDS = ["camp", "waystone", "exit", "quest", "respawn"] as const;
export type HudMapMarkKind = (typeof HUD_MAP_MARK_KINDS)[number];

/** 区域地图上地点名写在标记哪一侧。 */
export type MapLabelSide = "left" | "right" | "above" | "below";

export interface HudMapMark {
  readonly x: number;
  readonly y: number;
  readonly kind: HudMapMarkKind;
  /** 地点名（区域地图在标记旁写出，HUD 小地图不写）。 */
  readonly label?: string;
  /** 名字写在标记哪一侧；不给按左半边向右写、右半边向左写。 */
  readonly labelSide?: MapLabelSide;
}

/** 回城被打断的原因（02_requirements/09 §7：受到有效敌对伤害、移动、施法；玩家主动取消）。 */
export const RECALL_INTERRUPTS = ["damage", "move", "cast", "cancel", "control", "death", "map_change"] as const;
export type RecallInterrupt = (typeof RECALL_INTERRUPTS)[number];
/** 读条来源：不给是回城键；talisman 是归营符（文案写“归营”）。 */
export type RecallVia = "talisman";

/**
 * 回城读条（UI-HUD-007 回城部分）：只有服务端给的状态与绝对时间戳，客户端不算读条时长与冷却。
 * querying：重连中，回城结果未定；resumed：这个结果是重连后服务端给的确定结果。
 */
export type HudRecall =
  | { readonly state: "channeling"; readonly startedAtMs: number; readonly endsAtMs: number; readonly via?: RecallVia }
  | { readonly state: "querying" }
  | { readonly state: "arrived"; readonly resumed: boolean }
  | { readonly state: "interrupted"; readonly reason: RecallInterrupt; readonly cooldownEndsAtMs: number; readonly resumed: boolean; readonly via?: RecallVia }
  | { readonly state: "cooldown"; readonly cooldownEndsAtMs: number };

export type HudPhase = "loading" | "ready" | "error";

/** 经验条（DEC-2026-167）：当前境界节点的修为与突破所需，服务端下发原值。 */
export interface HudExp {
  readonly current: number;
  readonly required: number;
  /** 最近一次境界节点提升的世界 tick（服务端 realmNodeChanged）；有值时修为条闪一下，换值重放。 */
  readonly nodeUpTick?: number;
  /** 节点内修为已满、需突破（服务端 cultivation_full）；经验条一直显示“已满”。没给按未满处理。 */
  readonly full?: boolean;
}

export type EscortPhase = "following" | "too_far" | "waiting" | "recovering" | "ended";
export type EscortEndKind = "success" | "abandoned_too_far" | "escorter_died" | "objective_gone";

/** 护送提示（P2-A18）：阶段、检查点进度、离太远时的剩余秒数、结束原因。 */
export interface HudEscort {
  readonly phase: EscortPhase;
  readonly reached: number;
  readonly count: number;
  /** 离太远时距放弃还剩几秒（向上取整）；其他阶段为 0。 */
  readonly leftS: number;
  readonly end: EscortEndKind | null;
}

export interface HudView {
  readonly phase: HudPhase;
  readonly self: HudSelf | null;
  readonly target: HudTarget | null;
  /** 小地图任务点（米）：进行中任务里未完成的交互点，与世界光圈同一份数据；样例与旧视图可省略。 */
  readonly questPoints?: readonly { readonly x: number; readonly y: number }[];
  /** 首领条；没有战斗中的首领时为 null（样例与旧视图可省略）。 */
  readonly bossBar?: HudBossBar | null;
  /** 护送提示（P2-A18）；没有护送时为 null（样例与旧视图可省略）。 */
  readonly escort?: HudEscort | null;
  readonly net: NetLevel;
  readonly selfPos: { readonly x: number; readonly y: number };
  /** 自身朝向（毫度，0 朝东、逆时针为正），小地图箭头用。 */
  readonly selfFacingMdeg: number;
  readonly dots: readonly HudDot[];
  /** 视野内是否有可切换的目标（目标切换按钮的可用性）。 */
  readonly canCycle: boolean;
  readonly link: HudLink;
  /** 自己已倒下时有值，活着为空。 */
  readonly death: HudDeath | null;
  /** 技能区（UI-HUD-003）。 */
  readonly skillBar: HudSkillBar;
  /** 所在地图 ID（小地图上方的地图名按它取文案）；没有快照时为空串。 */
  readonly mapId: string;
  /** 修为进度；服务端没给时为空（经验条显示“—”）。 */
  readonly exp: HudExp | null;
  /** 回城条（P2-C10）；没有读条与冷却时为空。没给时按空处理。 */
  readonly recall?: HudRecall | null;
  /** 关键提示（UI-HUD-005）：站在敌方预警里或被锁定；没有为空。没给时按空处理。 */
  readonly danger?: HudDanger | null;
  /** 失控提示（P2-A02 接线）：自己身上最重的控制；没有为空。没给时按空处理。 */
  readonly control?: HudControl | null;
}

/** 控制的种类：硬控（眩晕、击飞、恐惧、震慑）、沉默、缴械、定身、击退。 */
export type HudControlKind = "hard" | "silence" | "disarm" | "root" | "knockback";

export interface HudControl {
  readonly statusId: string;
  readonly kind: HudControlKind;
  /** 剩余毫秒（服务端时刻算）；不知道时为 null，只显示名字。 */
  readonly remainingMs: number | null;
}

/** 小地图的静态形状（米）：地图尺寸与安全区轮廓。 */
export type HudZone =
  | { readonly kind: "circle"; readonly x: number; readonly y: number; readonly r: number }
  | { readonly kind: "polygon"; readonly points: readonly (readonly [number, number])[] };

/** 小地图上的刷怪池（米，圆）。 */
export interface HudSpawnArea {
  readonly x: number;
  readonly y: number;
  readonly r: number;
}

/** 小地图底图的地表材质层（米）：默认材质铺满，再依次盖区域、路线（与世界地面同一份烘焙数据）。 */
export interface HudGround {
  readonly defaultMaterial: string;
  readonly areas: readonly { readonly material: string; readonly points: readonly (readonly [number, number])[] }[];
  readonly paths: readonly { readonly material: string; readonly points: readonly (readonly [number, number])[]; readonly width: number }[];
}

export const EMPTY_GROUND: HudGround = { defaultMaterial: "grass", areas: [], paths: [] };

export interface HudMapShape {
  readonly widthM: number;
  readonly heightM: number;
  readonly safeZones: readonly HudZone[];
  /** 刷怪池：来自烘焙产物的刷怪圆，让玩家知道往哪走找怪。 */
  readonly spawnAreas: readonly HudSpawnArea[];
  readonly ground: HudGround;
  /** 阻挡轮廓（米，逆时针多边形）。 */
  readonly blockers: readonly (readonly (readonly [number, number])[])[];
}

export const IDLE_LINK: HudLink = { rttMs: null, attempt: 0, lost: null, canRetry: false };

export const EMPTY_HUD_VIEW: HudView = {
  phase: "loading",
  self: null,
  target: null,
  net: "ok",
  selfPos: { x: 0, y: 0 },
  selfFacingMdeg: 0,
  dots: [],
  canCycle: false,
  link: IDLE_LINK,
  death: null,
  skillBar: EMPTY_SKILL_BAR,
  mapId: "",
  exp: null,
};

/** 屏幕中央的关键提示（UI-HUD-005）。area：站在敌方范围预警里；targeted：被敌方单体技能锁定。 */
export interface HudDanger {
  readonly kind: "area" | "targeted";
  readonly remainingMs: number;
  /** 刚走出范围、停留淡出中（总指挥 2026-12-30）。 */
  readonly leaving?: true;
}
