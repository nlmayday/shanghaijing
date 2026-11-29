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
}

export type TextFieldProps = TextFieldBase &
  (
    | { readonly view: "ready" | "loading" }
    | { readonly view: "error"; readonly errorText: string }
    | { readonly view: "disabled"; readonly disabledReason: string }
  );

// 文本输入框：加载（只读）、空与正常（有无值与提示）、错误（带原因）、禁用（带原因）。
export function TextField(props: TextFieldProps): ReactElement {
  const { label, value, onChange, type = "text", autoComplete, hint, view } = props;
  const id = useId();
  const noteId = `${id}-note`;
  const note = props.view === "error" ? props.errorText : props.view === "disabled" ? props.disabledReason : null;
  return (
    <div className="ui-textfield" data-view={view}>
      <label className="ui-textfield__label" htmlFor={id}>
        {label}
      </label>
      <input
        id={id}
        className="ui-textfield__input"
        type={type}
        value={value}
        placeholder={hint}
        autoComplete={autoComplete}
        readOnly={view === "loading"}
        disabled={view === "disabled"}
        aria-busy={view === "loading"}
        aria-invalid={view === "error"}
        aria-describedby={note !== null ? noteId : undefined}
        onChange={(e) => onChange(e.target.value)}
      />
      {note !== null ? (
        <span id={noteId} className={`ui-textfield__note ui-textfield__note--${view}`} role={view === "error" ? "alert" : undefined}>
          {note}
        </span>
      ) : null}
    </div>
  );
}
