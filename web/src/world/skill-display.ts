// 技能的显示与指向数据：只把服务端在 SelfState.skills 下发的值（DEC-2026-121、ISS-159）换成米与界面用的种类，
// 客户端不读 data/config，也不留数值副本；距离、耗费、条件仍由服务端最终判定。
import type { SkillAimKind, SkillShape } from "../app/panels/hud/skill-types";
import { ShapeKind, SkillAimKind as ProtoAimKind, SkillMovement, type SkillDisplay as ProtoSkillDisplay } from "../gen/shj/v1/world_combat_pb";
import type { SelfStatus } from "../state/world";

export interface SkillDisplay {
  readonly skillId: string;
  /** 技能名文案键；服务端没给时为空串。 */
  readonly nameKey: string;
  readonly aimKind: SkillAimKind;
  readonly shape: SkillShape;
  /** 施放距离（米）；未知为 0。 */
  readonly rangeM: number;
  /** 服务端给了指向类技能的施放距离（range_mm 大于 0）。未知时不做超距提示，交服务端判定。 */
  readonly rangeKnown: boolean;
  readonly cost: number;
  readonly resourceId: string;
}

const MM_PER_M = 1000;
const MDEG_PER_DEG = 1000;

function aimOf(kind: ProtoAimKind): SkillAimKind {
  switch (kind) {
    case ProtoAimKind.DIRECTION:
      return "direction";
    case ProtoAimKind.GROUND:
      return "ground";
    case ProtoAimKind.SELF:
      return "self";
    default:
      return "target";
  }
}

function shapeOf(d: ProtoSkillDisplay): SkillShape {
  if (d.movement === SkillMovement.DASH) return { kind: "dash", lengthM: d.rangeMm / MM_PER_M };
  switch (d.shape) {
    case ShapeKind.CIRCLE:
      return { kind: "circle", radiusM: d.radiusMm / MM_PER_M };
    case ShapeKind.SECTOR:
      return { kind: "sector", radiusM: d.radiusMm / MM_PER_M, angleDeg: d.angleMdeg / MDEG_PER_DEG };
    case ShapeKind.RECT:
      return { kind: "rect", lengthM: d.lengthMm / MM_PER_M, widthM: d.widthMm / MM_PER_M };
    default:
      return { kind: "single" };
  }
}

/** 服务端下发的一条技能显示数据 → 界面用的形状（米、度）。 */
export function displayFromProto(d: ProtoSkillDisplay): SkillDisplay {
  return {
    skillId: d.skillId,
    nameKey: d.nameKey,
    aimKind: aimOf(d.aimKind),
    shape: shapeOf(d),
    rangeM: d.rangeMm / MM_PER_M,
    rangeKnown: d.rangeMm > 0,
    cost: Number(d.cost),
    resourceId: d.resourceId,
  };
}

/** 服务端没下发该技能的数据：按单体处理，距离与耗费未知（不提示），由服务端判定。 */
function unknownDisplay(skillId: string): SkillDisplay {
  return { skillId, nameKey: "", aimKind: "target", shape: { kind: "single" }, rangeM: 0, rangeKnown: false, cost: 0, resourceId: "" };
}

/** 从自身状态取一个技能的显示数据。 */
export function skillDisplayOf(self: Pick<SelfStatus, "skills"> | null, skillId: string): SkillDisplay {
  const d = self?.skills.get(skillId);
  return d === undefined ? unknownDisplay(skillId) : displayFromProto(d);
}

/** 普攻追击用的合法距离（毫米）：未下发时为无穷大，即不追击直接提交，由服务端判定超距。 */
export function attackRangeMmOf(self: Pick<SelfStatus, "skills"> | null, skillId: string): number {
  const d = skillDisplayOf(self, skillId);
  return d.rangeKnown ? d.rangeM * MM_PER_M : Number.POSITIVE_INFINITY;
}
