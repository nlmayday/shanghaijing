import type { ReactElement } from "react";
import { StatusCategory } from "../../../gen/shj/v1/world_combat_pb";
import { hasCopy, lookupCopy } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { Tooltip } from "../../../ui/Tooltip";
import { cssNumbers } from "../../../ui/css-vars";
import config from "./hud-config.json";
import { CONTROL_STATUS_IDS } from "./control-ids";
import { StatusCategoryGlyph, statusGlyphKey, statusIconIdOf } from "./status-glyphs";
import type { HudIconRenderer, HudStatus } from "./hud-types";

function statusName(statusId: string): string {
  const key = `loc.status.${statusId}.name`;
  return hasCopy(key) ? lookupCopy(key) : statusId;
}

const CATEGORY_KEYS = {
  [StatusCategory.HARD_CC]: "loc.ui.hud.status.category.hard_cc",
  [StatusCategory.ROOT]: "loc.ui.hud.status.category.root",
  [StatusCategory.KNOCKBACK]: "loc.ui.hud.status.category.knockback",
  [StatusCategory.BEHAVIOR_LIMIT]: "loc.ui.hud.status.category.behavior_limit",
  [StatusCategory.SLOW]: "loc.ui.hud.status.category.slow",
  [StatusCategory.ANTI_HEAL]: "loc.ui.hud.status.category.anti_heal",
  [StatusCategory.DOT]: "loc.ui.hud.status.category.dot",
  [StatusCategory.MARK]: "loc.ui.hud.status.category.mark",
  [StatusCategory.SHIELD]: "loc.ui.hud.status.category.shield",
  [StatusCategory.SUPER_ARMOR]: "loc.ui.hud.status.category.super_armor",
  [StatusCategory.BUFF_STAT]: "loc.ui.hud.status.category.buff_stat",
  [StatusCategory.SCHOOL_RESOURCE]: "loc.ui.hud.status.category.school_resource",
  [StatusCategory.INSTANCE_MECHANIC]: "loc.ui.hud.status.category.instance_mechanic",
  [StatusCategory.STAT_DEBUFF]: "loc.ui.hud.status.category.stat_debuff",
} as const;

/** 提示框：名称、效果类别、剩余时间（有时限才写）。服务端没下发数值与来源，暂不写（总指挥 2026-12-29）。 */
function StatusTip({ status, name }: { readonly status: HudStatus; readonly name: string }): ReactElement {
  const category = status.category === undefined || status.category === StatusCategory.UNSPECIFIED ? undefined : CATEGORY_KEYS[status.category];
  return (
    <span className="hud-status-tip">
      <strong className="hud-status-tip__name" data-harmful={status.harmful === true ? true : undefined}>
        {name}
      </strong>
      {category === undefined ? null : <span>{th("loc.ui.hud.status.category_line", { category: th(category) })}</span>}
      {status.timer === undefined ? null : <span>{th("loc.ui.hud.status.remaining", { seconds: status.timer.remainingS })}</span>}
    </span>
  );
}

// 状态图标（总指挥 2026-12-29，C14）：浅色图标在深色底板上，减益与增益边框分色；有时限的画转圈遮罩与剩余秒数，
// 无时限的（如地形减速在区域内一直生效）不画；悬停用通用提示框，自身框下的放在两行格右侧（不盖住头像），目标框里的照常在上方。
export function StatusIcons({ statuses, icon }: { readonly statuses: readonly HudStatus[]; readonly icon: HudIconRenderer }): ReactElement | null {
  if (statuses.length === 0) return null;
  return (
    <ul className="hud-status-row">
      {statuses.slice(0, config.statusIconMax).map((s) => {
        const name = statusName(s.statusId);
        return (
          <li key={s.statusId} className="hud-status" data-control={CONTROL_STATUS_IDS.has(s.statusId) ? true : undefined} data-harmful={s.harmful === true ? true : undefined}>
            <Tooltip block besideClosest=".hud-buffs" content={<StatusTip status={s} name={name} />}>
              {icon(statusIconIdOf(s.category, s.harmful === true), name, <StatusCategoryGlyph glyph={statusGlyphKey(s.category, s.harmful === true)} />)}
              {s.timer === undefined ? null : <span className="hud-status__sweep" style={cssNumbers({ "--status-left": s.timer.fraction })} aria-hidden="true" />}
              {s.timer === undefined ? null : <span className="hud-status__time">{s.timer.remainingS}</span>}
              {s.stacks > 1 ? <span className="hud-status__stacks">{s.stacks}</span> : null}
            </Tooltip>
          </li>
        );
      })}
    </ul>
  );
}
