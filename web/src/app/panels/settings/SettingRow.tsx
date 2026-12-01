// 设置窗口里的一行（P2-C11）：名称、范围标签（账号同步 / 仅本设备）、控件、提示。
// 账号同步的项：控件显示服务端视图的值，改动只报告意图（onChange），不在本地改值；仅本设备的项由调用方写本地存储。
import { useId, type ReactElement } from "react";
import { tset, tsetMaybe } from "../../../i18n/settings";
import type { SettingDef, SettingValue } from "./settings-model";

/** 账号项的来源：server 走服务端视图（标“账号同步”）；local 是合同落地前暂存本地（标“同步即将开放”）。 */
export type AccountMode = "server" | "local";

/** 范围标签的文案：账号项在 local 模式下标“同步即将开放”。 */
export function scopeText(scope: SettingDef["scope"], mode: AccountMode): string {
  return scope === "account" && mode === "local" ? tset("loc.ui.settings.scope.account_local") : tset(`loc.ui.settings.scope.${scope}`);
}

export interface SettingRowProps {
  readonly def: SettingDef;
  readonly accountMode: AccountMode;
  readonly value: SettingValue;
  /** 有值表示禁用，值就是原因（例如账号设置还没取到）。 */
  readonly disabledReason: string | null;
  /** 账号项已提交、等服务端回执。 */
  readonly syncing: boolean;
  readonly onChange: (value: SettingValue) => void;
}

const label = (def: SettingDef): string => tsetMaybe(`loc.ui.settings.item.${def.id}`) ?? def.id;
function optionLabel(def: SettingDef, option: string): string {
  const name = tsetMaybe(`loc.ui.settings.option.${def.id}.${option}`) ?? option;
  const m = def.optionMeters?.[option];
  return m === undefined ? name : tset("loc.ui.settings.option_meters", { name, m });
}

function Control({ def, value, disabled, labelId, onChange }: { readonly def: SettingDef; readonly value: SettingValue; readonly disabled: boolean; readonly labelId: string; readonly onChange: (v: SettingValue) => void }): ReactElement {
  if (def.kind === "toggle") {
    return (
      <label className="settings-toggle">
        <input type="checkbox" aria-labelledby={labelId} checked={value === true} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
      </label>
    );
  }
  if (def.kind === "choice") {
    return (
      <select className="settings-select" aria-labelledby={labelId} value={String(value)} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
        {def.options.map((o) => (
          <option key={o} value={o}>
            {optionLabel(def, o)}
          </option>
        ))}
      </select>
    );
  }
  return (
    <span className="settings-range">
      <input type="range" aria-labelledby={labelId} min={def.min} max={def.max} step={def.step} value={Number(value)} disabled={disabled} onChange={(e) => onChange(Number(e.target.value))} />
      <output className="settings-range__value">{tset("loc.ui.settings.percent", { value: Number(value) })}</output>
    </span>
  );
}

export function SettingRow({ def, accountMode, value, disabledReason, syncing, onChange }: SettingRowProps): ReactElement {
  const labelId = useId();
  const hint = disabledReason ?? tsetMaybe(`loc.ui.settings.hint.${def.id}`);
  return (
    <li className="settings-row" data-setting={def.id} data-disabled={disabledReason !== null || undefined}>
      <div className="settings-row__text">
        <span className="settings-row__head">
          <span className="settings-row__label" id={labelId}>
            {label(def)}
          </span>
          <span className="settings-row__scope" data-scope={def.scope}>
            {scopeText(def.scope, accountMode)}
          </span>
          {def.trial === true ? <span className="settings-row__trial">{tset("loc.ui.settings.trial")}</span> : null}
          {syncing ? <span className="settings-row__sync">{tset("loc.ui.settings.syncing")}</span> : null}
        </span>
        {hint !== null ? <span className="settings-row__hint">{hint}</span> : null}
      </div>
      <Control def={def} value={value} disabled={disabledReason !== null} labelId={labelId} onChange={onChange} />
    </li>
  );
}

export { label as settingLabel };
