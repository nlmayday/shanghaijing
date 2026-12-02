import type { ReactElement, ReactNode } from "react";
import "./shared.css";
import "./checkbox.css";

export interface CheckboxProps {
  readonly label: ReactNode;
  readonly checked: boolean;
  readonly onChange: (next: boolean) => void;
  /** 有原因即禁用，原因显示在下方。 */
  readonly disabledReason?: string;
  readonly errorText?: string;
}

// 勾选框：正常、已勾选、错误、禁用；空格键切换，点文字同样切换。
export function Checkbox({ label, checked, onChange, disabledReason, errorText }: CheckboxProps): ReactElement {
  const disabled = disabledReason !== undefined;
  const flip = (): void => {
    if (!disabled) onChange(!checked);
  };
  const isError = !disabled && errorText !== undefined;
  const note = disabled ? disabledReason : (errorText ?? null);
  return (
    <div className="ui-checkbox" data-disabled={disabled}>
      <span className="ui-checkbox__row" onClick={flip}>
        <button
          type="button"
          role="checkbox"
          className="ui-checkbox__box"
          aria-checked={checked}
          aria-disabled={disabled}
          aria-invalid={errorText !== undefined}
          aria-label={typeof label === "string" ? label : undefined}
          onClick={(e) => {
            e.stopPropagation();
            flip();
          }}
          onKeyDown={(e) => {
            if (e.key === " ") {
              e.preventDefault();
              flip();
            }
          }}
        />
        <span>{label}</span>
      </span>
      {note !== null ? (
        <span className={isError ? "ui-checkbox__note ui-checkbox__note--error" : "ui-checkbox__note"} role={isError ? "alert" : undefined}>
          {note}
        </span>
      ) : null}
    </div>
  );
}
