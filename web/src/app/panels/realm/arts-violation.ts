// 技能装配被拒的说明（P2-A09b）：服务端回 SKILL_LOADOUT_INVALID 并带 LoadoutRejected（违规种类、技能、节点），
// 这里只把它换成文案；规则本身与上限数值都在服务端，客户端不判、不写死数值。
import { LoadoutViolation } from "../../../gen/shj/v1/asset_pb";
import { realmNodeLabel } from "../../../i18n/realm";
import { tr } from "../../../i18n/realm-panel";

export interface LoadoutRejection {
  readonly violation: number;
  readonly skillId: string;
  readonly node: number;
}

/** 违规说明；未标明的违规返回 null（调用方用错误码的通用文案）。 */
export function loadoutViolationText(r: LoadoutRejection, skillName: (id: string) => string): string | null {
  const skill = skillName(r.skillId);
  const node = realmNodeLabel(r.node);
  switch (r.violation) {
    case LoadoutViolation.SLOT_LOCKED:
      return tr("loc.ui.art.violation.slot_locked", { node });
    case LoadoutViolation.SKILL_LOCKED:
      return tr("loc.ui.art.violation.skill_locked", { skill, node });
    case LoadoutViolation.SKILL_NOT_ALLOWED:
      return tr("loc.ui.art.violation.skill_not_allowed", { skill });
    case LoadoutViolation.DUPLICATE:
      return tr("loc.ui.art.violation.duplicate", { skill });
    case LoadoutViolation.CURRENT_MANUAL_LIMIT:
      return tr("loc.ui.art.violation.current_manual_limit", { skill });
    case LoadoutViolation.OTHER_MANUAL_LIMIT:
      return tr("loc.ui.art.violation.other_manual_limit", { skill });
    case LoadoutViolation.FINISHER_WRONG_MANUAL:
      return tr("loc.ui.art.violation.finisher_wrong_manual", { skill });
    default:
      return null;
  }
}
