import { useState, type ReactElement } from "react";
import { lookupCopy, t } from "../../i18n";
import type { AccountError } from "../../state/account";
import { Button, Tabs, TextField } from "../../ui";
import "./account.css";

export type AuthMode = "login" | "register";

export interface LoginSubmit {
  readonly mode: AuthMode;
  readonly accountName: string;
  readonly password: string;
  readonly requestId: string;
}

export interface LoginFormProps {
  readonly view: "loading" | "form";
  readonly mode: AuthMode;
  readonly onModeChange: (mode: AuthMode) => void;
  readonly initial?: { readonly accountName: string; readonly password: string };
  readonly pending: boolean;
  readonly error: AccountError | null;
  /** 非错误的提示（例如“注册成功，请登录”）。 */
  readonly notice?: string | null;
  /** 有原因即整体不能提交（服务维护、版本不兼容）。 */
  readonly blockedReason: string | null;
  readonly onSubmit: (submit: LoginSubmit) => void;
}

type SubmitState =
  | { readonly state: "idle" | "pending" }
  | { readonly state: "disabled"; readonly disabledReason: string };

function submitState(props: LoginFormProps, invalidReason: string | null): SubmitState {
  if (props.pending) return { state: "pending" };
  if (props.blockedReason !== null) return { state: "disabled", disabledReason: props.blockedReason };
  if (invalidReason !== null) return { state: "disabled", disabledReason: invalidReason };
  return { state: "idle" };
}

// UI-ACC-002 登录与注册表单。输入检查只做“填了没有、两次一致”，格式与可用性以服务端返回为准。
export function LoginForm(props: LoginFormProps): ReactElement {
  const { mode, pending, error } = props;
  const [accountName, setAccountName] = useState(props.initial?.accountName ?? "");
  const [password, setPassword] = useState(props.initial?.password ?? "");
  const [confirm, setConfirm] = useState("");

  const tabs = [
    { id: "login", label: t("loc.ui.login.tab_login") },
    { id: "register", label: t("loc.ui.login.tab_register") },
  ];
  const changeMode = (id: string): void => props.onModeChange(id === "register" ? "register" : "login");

  if (props.view === "loading") {
    return (
      <Tabs view="loading" tabs={tabs} activeId={mode} onChange={changeMode} />
    );
  }

  let invalidReason: string | null = null;
  if (accountName.length === 0 || password.length === 0) invalidReason = t("loc.ui.login.need_fields");
  else if (mode === "register" && confirm !== password) invalidReason = t("loc.ui.login.password_mismatch");

  const fieldView = pending ? ({ view: "loading" } as const) : ({ view: "ready" } as const);
  const submit = submitState(props, invalidReason);
  const label = mode === "login" ? t("loc.ui.login.submit_login") : t("loc.ui.login.submit_register");

  return (
    <Tabs view="ready" tabs={tabs} activeId={mode} onChange={changeMode}>
      <div className="acct-form">
        <TextField
          {...fieldView}
          label={t("loc.ui.login.account")}
          hint={t("loc.ui.login.account_hint")}
          autoComplete="username"
          value={accountName}
          onChange={setAccountName}
        />
        <TextField
          {...fieldView}
          type="password"
          label={t("loc.ui.login.password")}
          hint={t("loc.ui.login.password_hint")}
          autoComplete={mode === "login" ? "current-password" : "new-password"}
          value={password}
          onChange={setPassword}
        />
        {mode === "register" ? (
          <TextField
            {...fieldView}
            type="password"
            label={t("loc.ui.login.confirm_password")}
            autoComplete="new-password"
            value={confirm}
            onChange={setConfirm}
          />
        ) : null}
        <p className="acct-row">
          <span>{t("loc.ui.login.real_name_label")}</span>
          <span className="acct-row__value">{t("loc.ui.login.real_name_skipped")}</span>
        </p>
        {props.notice != null ? (
          <p className="acct-note" role="status">
            {props.notice}
          </p>
        ) : null}
        {error !== null ? (
          <p className="acct-error" role="alert">
            {lookupCopy(error.copyKey)}
          </p>
        ) : null}
        <Button
          {...submit}
          label={label}
          onPress={(requestId) => props.onSubmit({ mode, accountName, password, requestId })}
        />
      </div>
    </Tabs>
  );
}
