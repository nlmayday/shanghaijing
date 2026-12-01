// 恢复默认的确认框（P2-C11；02_requirements/15 §12 末段“恢复默认前展示将重置的范围”）：列出当前分类将被重置的每一项及其范围。
import type { ReactElement } from "react";
import { tset } from "../../../i18n/settings";
import { ConfirmDialog } from "../../../ui";
import { resetPlan, type SettingCategory } from "./settings-model";
import { scopeText, settingLabel, type AccountMode } from "./SettingRow";

export interface SettingsResetProps {
  readonly category: SettingCategory;
  readonly inline: boolean;
  readonly accountMode: AccountMode;
  readonly onConfirm: () => void;
  readonly onCancel: () => void;
}

export function SettingsReset({ category, inline, accountMode, onConfirm, onCancel }: SettingsResetProps): ReactElement {
  const plan = resetPlan(category);
  const defs = [...plan.device, ...plan.account];
  const facts = {
    object: tset("loc.ui.settings.reset_object", { category: tset(`loc.ui.settings.tab.${category}`), count: defs.length }),
    result: tset(accountMode === "local" ? "loc.ui.settings.reset_result_local" : "loc.ui.settings.reset_result"),
  };
  return (
    <ConfirmDialog title={tset("loc.ui.settings.reset_title")} facts={facts} confirmLabel={tset("loc.ui.settings.reset_ok")} inline={inline} state="idle" onConfirm={onConfirm} onCancel={onCancel}>
      <p className="settings-reset__label">{tset("loc.ui.settings.reset_list")}</p>
      <ul className="settings-reset__list">
        {defs.map((d) => (
          <li key={d.id} className="settings-reset__item">
            <span>{settingLabel(d)}</span>
            <span className="settings-row__scope" data-scope={d.scope}>
              {scopeText(d.scope, accountMode)}
            </span>
          </li>
        ))}
      </ul>
    </ConfirmDialog>
  );
}
