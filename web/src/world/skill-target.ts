// C12 客户端预备（总指挥 2026-12-26）：技能目标规则与实体敌我的客户端类型，以及施放时带哪个目标的预判。
// 字段按与后端商定的草案：SkillDisplay.target_rule（SkillTargetRule）、EntityAppearance.stance（GroundAreaStance，
// 服务端按观察者算，自己为 FRIENDLY）。生成代码到了以后只在转换处把枚举换成这里的字符串，逻辑不动。
// 这些只是界面预判，能不能放、对谁放最终由服务端校验。
import { GroundAreaStance } from "../gen/shj/v1/world_combat_pb";

/** SkillTargetRule：UNSPECIFIED 为旧服务端（没下发规则），照现在的口径。 */
export type SkillTargetRule = "unspecified" | "enemy" | "ally" | "ally_or_self" | "direction" | "ground_point" | "self" | "self_area";

/** 实体对自己的敌我（GroundAreaStance）；服务端没给为 unknown。 */
export type Stance = "unknown" | "hostile" | "friendly" | "neutral";

const STANCES: Readonly<Record<GroundAreaStance, Stance>> = {
  [GroundAreaStance.UNSPECIFIED]: "unknown",
  [GroundAreaStance.HOSTILE]: "hostile",
  [GroundAreaStance.FRIENDLY]: "friendly",
  [GroundAreaStance.NEUTRAL]: "neutral",
};

/** 协议的敌我（EntityAppearance.stance、GroundArea.stance）→ 客户端敌我；没见过的新值按未知。 */
export const stanceFromProto = (s: GroundAreaStance): Stance => STANCES[s] ?? "unknown";

export interface TargetCandidate {
  readonly id: bigint;
  readonly stance: Stance;
}

export type TargetBlock = "no_target" | "need_ally" | "need_enemy";

export type SkillTarget =
  | { readonly kind: "entity"; readonly id: bigint }
  /** 默认对自己（友方或自己的技能没选中友方时）。 */
  | { readonly kind: "self"; readonly id: bigint }
  /** 方向、地面点、自身、自身范围：不需要目标。 */
  | { readonly kind: "untargeted" }
  | { readonly kind: "none"; readonly reason: TargetBlock };

const UNTARGETED: ReadonlySet<SkillTargetRule> = new Set(["direction", "ground_point", "self", "self_area"]);

export function resolveSkillTarget(rule: SkillTargetRule, selected: TargetCandidate | null, selfId: bigint): SkillTarget {
  if (UNTARGETED.has(rule)) return { kind: "untargeted" };
  const friendly = selected !== null && (selected.stance === "friendly" || selected.id === selfId);
  if (rule === "ally_or_self") return selected !== null && friendly ? { kind: "entity", id: selected.id } : { kind: "self", id: selfId };
  if (rule === "ally") return selected !== null && friendly ? { kind: "entity", id: selected.id } : { kind: "none", reason: "need_ally" };
  if (selected === null) return { kind: "none", reason: "no_target" };
  if (rule === "enemy" && selected.stance === "friendly") return { kind: "none", reason: "need_enemy" };
  return { kind: "entity", id: selected.id };
}

/** 特效调淡用的三态（display-settings.ts 的 isAlly）：友方 true、敌方 false，中立与未知按没有敌我数据（null）。 */
export function allyOfStance(stance: Stance): boolean | null {
  if (stance === "friendly") return true;
  if (stance === "hostile") return false;
  return null;
}

/** 特效调淡按实体外观的敌我（EntityAppearance.stance）：友方 true、敌方 false，未知与不在视野 null。 */
export function allyOfEntity(entities: ReadonlyMap<bigint, { readonly stance: GroundAreaStance }>, id: bigint): boolean | null {
  const e = entities.get(id);
  return e === undefined ? null : allyOfStance(stanceFromProto(e.stance));
}
