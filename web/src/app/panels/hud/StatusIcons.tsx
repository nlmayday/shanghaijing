import type { ReactElement } from "react";
import { hasCopy, lookupCopy } from "../../../i18n";
import config from "./hud-config.json";
import { CONTROL_STATUS_IDS } from "./control-ids";
import { StatusGlyph } from "./status-glyph";
import { statusIconId } from "./hud-model";
import type { HudIconRenderer, HudStatus } from "./hud-types";

function statusName(statusId: string): string {
  const key = `loc.status.${statusId}.name`;
  return hasCopy(key) ? lookupCopy(key) : statusId;
}

// 状态图标行：16 像素的浅色图标在深色底板上才看得清，所以每个图标都带底板。
export function StatusIcons({ statuses, icon }: { readonly statuses: readonly HudStatus[]; readonly icon: HudIconRenderer }): ReactElement | null {
  if (statuses.length === 0) return null;
  return (
    <ul className="hud-status-row">
      {statuses.slice(0, config.statusIconMax).map((s) => (
        <li key={s.statusId} className="hud-status" title={statusName(s.statusId)} data-control={CONTROL_STATUS_IDS.has(s.statusId) ? true : undefined} data-harmful={s.harmful === true ? true : undefined}>
          {icon(statusIconId(s.statusId), statusName(s.statusId))}
          <StatusGlyph name={statusName(s.statusId)} />
          {s.stacks > 1 ? <span className="hud-status__stacks">{s.stacks}</span> : null}
        </li>
      ))}
    </ul>
  );
}
