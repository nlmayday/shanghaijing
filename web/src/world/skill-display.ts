import type { SkillAimKind, SkillShape } from "../app/panels/hud/skill-types";
import table from "./skill-display.json";

/** 技能的显示与指向数据。正式来源是服务端下发（ISS-158），下发前用 skill-display.json 的占位。 */
export interface SkillDisplay {
  readonly skillId: string;
  readonly aimKind: SkillAimKind;
  readonly shape: SkillShape;
  readonly rangeM: number;
  readonly cost: number;
  readonly resourceId: string;
}

interface RawDisplay {
  readonly aimKind: string;
  readonly shape: { readonly kind: string; readonly radiusM?: number; readonly angleDeg?: number; readonly lengthM?: number; readonly widthM?: number };
  readonly rangeM: number;
  readonly cost: number;
  readonly resourceId: string;
}

const AIM_KINDS: readonly string[] = ["target", "direction", "ground", "self"];

function shapeOf(raw: RawDisplay["shape"]): SkillShape {
  switch (raw.kind) {
    case "circle":
      return { kind: "circle", radiusM: raw.radiusM ?? 0 };
    case "sector":
      return { kind: "sector", radiusM: raw.radiusM ?? 0, angleDeg: raw.angleDeg ?? 0 };
    case "rect":
      return { kind: "rect", lengthM: raw.lengthM ?? 0, widthM: raw.widthM ?? 0 };
    case "dash":
      return { kind: "dash", lengthM: raw.lengthM ?? 0 };
    default:
      return { kind: "single" };
  }
}

function displayOf(skillId: string, raw: RawDisplay): SkillDisplay {
  const aimKind = AIM_KINDS.includes(raw.aimKind) ? (raw.aimKind as SkillAimKind) : "target";
  return { skillId, aimKind, shape: shapeOf(raw.shape), rangeM: raw.rangeM, cost: raw.cost, resourceId: raw.resourceId };
}

const SKILLS: Readonly<Record<string, RawDisplay>> = table.skills;

/** 取技能的显示数据；表里没有的技能用兜底值（单体、占位距离），服务端仍会校验。 */
export function skillDisplayOf(skillId: string): SkillDisplay {
  return displayOf(skillId, SKILLS[skillId] ?? table.fallback);
}
