// 测试用：服务端在 SelfState.skills 下发的剑修技能显示数据（测试替身，不进正式构建）。
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { ShapeKind, SkillAimKind, SkillDisplaySchema, SkillMovement, type SkillDisplay as ProtoSkillDisplay } from "../../gen/shj/v1/world_combat_pb";
import { displayFromProto, type SkillDisplay } from "../skill-display";

const T = SkillAimKind.TARGET;
const D = SkillAimKind.DIRECTION;

const RAW: readonly MessageInitShape<typeof SkillDisplaySchema>[] = [
  { skillId: "qmj_a0", aimKind: T, shape: ShapeKind.SINGLE, rangeMm: 2200, cost: 0n },
  { skillId: "qmj_a1", aimKind: D, shape: ShapeKind.SECTOR, radiusMm: 2500, angleMdeg: 90000, rangeMm: 2500, cost: 6n },
  { skillId: "qmj_a2", aimKind: D, movement: SkillMovement.DASH, shape: ShapeKind.SINGLE, rangeMm: 6000, cost: 13n },
  { skillId: "qmj_a3", aimKind: D, shape: ShapeKind.SECTOR, radiusMm: 3500, angleMdeg: 90000, rangeMm: 3500, cost: 7n },
  { skillId: "qmj_s1", aimKind: T, shape: ShapeKind.SINGLE, rangeMm: 2200, cost: 10n },
  { skillId: "qmj_s2", aimKind: T, movement: SkillMovement.DASH_TO_TARGET, shape: ShapeKind.SINGLE, rangeMm: 7000, cost: 9n },
  { skillId: "qmj_q1", aimKind: SkillAimKind.SELF, shape: ShapeKind.CIRCLE, radiusMm: 3000, rangeMm: 0, cost: 7n },
  { skillId: "qmj_q2", aimKind: SkillAimKind.GROUND, shape: ShapeKind.CIRCLE, radiusMm: 2500, rangeMm: 5000, cost: 9n },
];

export const TEST_SKILLS: readonly ProtoSkillDisplay[] = RAW.map((d) => create(SkillDisplaySchema, { resourceId: "mp", movement: SkillMovement.NONE, ...d }));

/** 按技能 ID 取测试数据换成的界面显示数据。 */
export function testDisplayOf(skillId: string): SkillDisplay {
  const d = TEST_SKILLS.find((x) => x.skillId === skillId);
  if (d === undefined) throw new Error(`no test skill ${skillId}`);
  return displayFromProto(d);
}
