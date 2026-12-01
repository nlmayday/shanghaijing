import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import config from "./hud-config.json";
import type { HudSkill, SkillSlot } from "./skill-types";

const MS_PER_S = 1000;

/** 技能格悬停提示（P1-C19）：技能名、快捷键、冷却、施放距离；数值都是服务端下发的显示数据。 */
export function SkillTip({ skill }: { readonly skill: HudSkill }): ReactElement {
  return (
    <>
      <span className="ui-tip__title">{skill.name}</span>
      <span className="ui-tip__line">{th("loc.ui.hud.skill.tip_key", { key: config.keyLabels[skill.slot] })}</span>
      {skill.cooldownTotalMs > 0 ? <span className="ui-tip__line">{th("loc.ui.hud.skill.tip_cooldown", { seconds: skill.cooldownTotalMs / MS_PER_S })}</span> : null}
      {Number.isFinite(skill.rangeM) && skill.rangeM > 0 ? <span className="ui-tip__line">{th("loc.ui.hud.skill.tip_range", { meters: skill.rangeM })}</span> : null}
    </>
  );
}

/** 未开放技能位的提示。 */
export function LockedSlotTip({ slot }: { readonly slot: SkillSlot }): ReactElement {
  return (
    <>
      <span className="ui-tip__title">{th("loc.ui.hud.skill.slot_locked")}</span>
      <span className="ui-tip__line">{th("loc.ui.hud.skill.tip_key", { key: config.keyLabels[slot] })}</span>
      <span className="ui-tip__line">{th("loc.ui.hud.skill.slot_locked_reason")}</span>
    </>
  );
}
