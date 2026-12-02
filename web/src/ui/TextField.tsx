import { useId, type ReactElement } from "react";
import "./shared.css";
import "./text-field.css";

interface TextFieldBase {
  readonly label: string;
  readonly value: string;
  readonly onChange: (value: string) => void;
  readonly type?: "text" | "password";
  readonly autoComplete?: string;
  /** 输入框为空时的提示。 */
  readonly hint?: string;
  readonly autoFocus?: boolean;
  /** 输入框左侧的图标（登录页：人形、锁）。 */
  readonly icon?: "user" | "lock";
}

export type TextFieldProps = TextFieldBase &
  (
    | { readonly view: "ready" | "loading" }
    | { readonly view: "error"; readonly errorText: string }
    | { readonly view: "disabled"; readonly disabledReason: string }
  );

// 文本输入框：加载（只读）、空与正常（有无值与提示）、错误（带原因）、禁用（带原因）。
export function TextField(props: TextFieldProps): ReactElement {
  const { label, value, onChange, type = "text", autoComplete, hint, view, autoFocus, icon } = props;
  const id = useId();
  const noteId = `${id}-note`;
  const note = props.view === "error" ? props.errorText : props.view === "disabled" ? props.disabledReason : null;
  return (
    <div className="ui-textfield" data-view={view}>
      <label className="ui-textfield__label" htmlFor={id}>
        {label}
      </label>
      <span className="ui-textfield__field" data-icon={icon}>
      {icon !== undefined ? (
        <svg className="ui-textfield__icon" data-icon={icon} aria-hidden="true" viewBox="0 0 24 24">
          {icon === "user" ? (
            <path fill="currentColor" d="M12 12a4.5 4.5 0 1 0 0-9 4.5 4.5 0 0 0 0 9Zm0 2.2c-4.4 0-8 2.2-8 5.3V21h16v-1.5c0-3.1-3.6-5.3-8-5.3Z" />
          ) : (
            <path fill="currentColor" d="M17 9h-1V7a4 4 0 0 0-8 0v2H7a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-8a2 2 0 0 0-2-2Zm-7-2a2 2 0 0 1 4 0v2h-4V7Zm3 9.7V18h-2v-1.3a1.6 1.6 0 1 1 2 0Z" />
          )}
        </svg>
      ) : null}
      <input
        id={id}
        className="ui-textfield__input"
        type={type}
        value={value}
        placeholder={hint}
        autoComplete={autoComplete}
        autoFocus={autoFocus}
        readOnly={view === "loading"}
        disabled={view === "disabled"}
        aria-busy={view === "loading"}
        aria-invalid={view === "error"}
        aria-describedby={note !== null ? noteId : undefined}
        onChange={(e) => onChange(e.target.value)}
      />
      </span>
      {/* 提示行位置固定预留：有无提示、有无错误，输入框和下面的内容都不动。 */}
      <span
        id={note !== null ? noteId : undefined}
        className={`ui-textfield__note${note !== null ? ` ui-textfield__note--${view}` : ""}`}
        role={view === "error" && note !== null ? "alert" : undefined}
        aria-hidden={note === null ? true : undefined}
      >
        {note}
      </span>
    </div>
  );
}
