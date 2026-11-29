// HUD 的展示数据（P1-C09）。全是普通数据：由世界侧从状态层取出后交给 HUD，HUD 自己不引用状态层、协议与 PixiJS，
// 这样 HUD 分包不会把世界模块拖进来。位置单位是米，生命等数值是服务端下发的原值。
import type { ReactElement } from "react";
import type { ResourceId } from "../../../assets/manifest";

/** 位图图标由世界页注入：HUD 分包自己不引用资源加载器（见 world/hud-icon.tsx）。 */
export type HudIconRenderer = (id: ResourceId, label: string) => ReactElement;

export type NetLevel = "ok" | "weak" | "down";

export interface HudStatus {
  /** 状态 ID（skill/status 表行 id）；图标按资源 ID 规则取。 */
  readonly statusId: string;
  readonly stacks: number;
}

export interface HudSelf {
  readonly name: string;
  readonly realmNode: number;
  readonly hp: number;
  readonly hpMax: number;
  readonly mp: number;
  readonly mpMax: number;
  readonly shield: number;
  readonly alive: boolean;
  readonly inSafeZone: boolean;
  readonly statuses: readonly HudStatus[];
}

export type HudTargetKind = "monster" | "player" | "dummy";

export interface HudTarget {
  readonly id: string;
  readonly kind: HudTargetKind;
  readonly name: string;
  /** 怪物模板 ID；玩家与木桩为空。 */
  readonly templateId: string;
  readonly hp: number;
  readonly hpMax: number;
  readonly shield: number;
  /** 离自己的距离，米，保留一位小数。 */
  readonly distanceM: number;
  readonly statuses: readonly HudStatus[];
}

export interface HudDot {
  readonly x: number;
  readonly y: number;
  readonly kind: "player" | "monster";
}

export type HudPhase = "loading" | "ready" | "error";

export interface HudView {
  readonly phase: HudPhase;
  readonly self: HudSelf | null;
  readonly target: HudTarget | null;
  readonly net: NetLevel;
  readonly selfPos: { readonly x: number; readonly y: number };
  readonly dots: readonly HudDot[];
  /** 视野内是否有可切换的目标（目标切换按钮的可用性）。 */
  readonly canCycle: boolean;
}

/** 小地图的静态形状（米）：地图尺寸与安全区轮廓。 */
export type HudZone =
  | { readonly kind: "circle"; readonly x: number; readonly y: number; readonly r: number }
  | { readonly kind: "polygon"; readonly points: readonly (readonly [number, number])[] };

export interface HudMapShape {
  readonly widthM: number;
  readonly heightM: number;
  readonly safeZones: readonly HudZone[];
}

export const EMPTY_HUD_VIEW: HudView = {
  phase: "loading",
  self: null,
  target: null,
  net: "ok",
  selfPos: { x: 0, y: 0 },
  dots: [],
  canCycle: false,
};
