import { useState, type KeyboardEvent, type MouseEvent, type ReactElement, type ReactNode } from "react";
import { lookupCopy, t } from "../../i18n";
import type { AccountError } from "../../state/account";
import { Button, Checkbox, StateView, TextField } from "../../ui";
import "./account.css";

export type AuthMode = "login" | "register";

export interface LoginSubmit {
  readonly mode: AuthMode;
  readonly accountName: string;
  readonly password: string;
  readonly requestId: string;
  /** 登录页的“记住账号”勾选。 */
  readonly remember?: boolean;
  /** 注册时玩家已接受的协议版本号（服务端 GetRegistrationAgreement 给的，随注册请求发出，P2-B18）。 */
  readonly agreementVersion?: number;
}

/** 注册协议（注册页打开时向服务端取）：取中、取到（版本与正文文案键）、取不到。 */
export type AgreementView =
  | { readonly phase: "loading" }
  | { readonly phase: "ready"; readonly version: number; readonly documentKey: string }
  | { readonly phase: "error" };

export interface LoginFormProps {
  readonly view: "loading" | "form";
  readonly mode: AuthMode;
  readonly onModeChange: (mode: AuthMode) => void;
  readonly initial?: { readonly accountName: string; readonly password: string; readonly remember?: boolean };
  readonly pending: boolean;
  readonly error: AccountError | null;
  /** 非错误的提示（例如“注册成功，请登录”）。 */
  readonly notice?: string | null;
  /** 有原因即整体不能提交（服务维护、版本不兼容、所选区服维护）。 */
  readonly blockedReason: string | null;
  /** 注册页的协议；登录页不用。没给按取中处理（注册不能提交）。 */
  readonly agreement?: AgreementView;
  readonly onAgreementRetry?: () => void;
  /** 主按钮下方的内容（登录页放区服与公告）。 */
  readonly after?: ReactNode;
  readonly onSubmit: (submit: LoginSubmit) => void;
}

type SubmitState =
  | { readonly state: "idle" | "pending" }
  | { readonly state: "disabled"; readonly disabledReason: string; readonly awaiting?: boolean };

function submitState(props: LoginFormProps, invalidReason: string | null): SubmitState {
  if (props.pending) return { state: "pending" };
  if (props.blockedReason !== null) return { state: "disabled", disabledReason: props.blockedReason };
  // 还没填完、两次密码不一致这类输入未就绪是可预期的：待填写态（保持外形只降亮度）；区服维护等走上一行的真正禁用。
  if (invalidReason !== null) return { state: "disabled", disabledReason: invalidReason, awaiting: true };
  return { state: "idle" };
}

interface Draft {
  readonly accountName: string;
  readonly password: string;
  readonly confirm: string;
  readonly agreed: boolean;
}

/** 提交不了的原因，以及这条原因是否已在字段下就地显示（不再在按钮下重复）。 */
function agreementReason(a: AgreementView): string | null {
  if (a.phase === "loading") return t("loc.ui.login.agreement_loading");
  if (a.phase === "error") return t("loc.ui.login.agreement_error");
  return null;
}

function invalidReason(mode: AuthMode, d: Draft, mismatchShown: boolean, agreement: AgreementView): { readonly text: string | null; readonly inline: boolean } {
  if (d.accountName.length === 0 || d.password.length === 0) return { text: t("loc.ui.login.need_fields"), inline: false };
  if (mode === "register" && d.confirm !== d.password) return { text: t("loc.ui.login.password_mismatch"), inline: mismatchShown };
  if (mode === "register" && !d.agreed) return { text: t("loc.ui.login.need_agree"), inline: false };
  const blocked = mode === "register" ? agreementReason(agreement) : null;
  if (blocked !== null) return { text: blocked, inline: agreement.phase === "error" };
  return { text: null, inline: false };
}

type FieldView = { readonly view: "ready" | "loading" } | { readonly view: "error"; readonly errorText: string };

function fieldView(pending: boolean, errorText: string | null): FieldView {
  if (pending) return { view: "loading" };
  return errorText === null ? { view: "ready" } : { view: "error", errorText };
}

// 登录页按 Enter 等同点击主按钮（主按钮上标着 Enter）。
function pressPrimaryOnEnter(e: KeyboardEvent<HTMLElement>): void {
  if (e.key !== "Enter" || !(e.target instanceof HTMLInputElement)) return;
  e.currentTarget.querySelector<HTMLButtonElement>(".ui-button--hero")?.click();
}

interface FieldsProps {
  readonly mode: AuthMode;
  readonly pending: boolean;
  readonly draft: Draft;
  /** 离开过的字段（格式类错误在离开时才提示）。 */
  readonly touched: ReadonlySet<string>;
  /** 点过提交（必填类错误在这之后才提示）。 */
  readonly attempted: boolean;
  readonly onTouch: (name: string) => void;
  readonly onPatch: (p: Partial<Draft>) => void;
}

// 账号名、密码（注册时再加确认密码）。必填类（为空）点过提交才就地提示；格式类（两次密码不一致）离开确认框时提示。
function AuthFields({ mode, pending, draft, touched, attempted, onTouch, onPatch }: FieldsProps): ReactElement {
  const need = (name: "accountName" | "password" | "confirm", text: string): string | null => (attempted && draft[name] === "" ? text : null);
  const mismatch = mode === "register" && touched.has("confirm") && draft.confirm !== "" && draft.confirm !== draft.password ? t("loc.ui.login.password_mismatch") : null;
  return (
    <>
      <div onBlur={() => onTouch("accountName")}>
        <TextField
          {...fieldView(pending, need("accountName", t("loc.ui.login.account_need")))}
          label={t("loc.ui.login.account")}
          hint={t("loc.ui.login.account_hint")}
          icon="user"
          autoComplete="username"
          autoFocus
          value={draft.accountName}
          onChange={(v) => onPatch({ accountName: v })}
        />
      </div>
      <div onBlur={() => onTouch("password")}>
        <TextField
          {...fieldView(pending, need("password", t("loc.ui.login.password_need")))}
          type="password"
          icon="lock"
          label={t("loc.ui.login.password")}
          hint={t("loc.ui.login.password_hint")}
          autoComplete={mode === "login" ? "current-password" : "new-password"}
          value={draft.password}
          onChange={(v) => onPatch({ password: v })}
        />
      </div>
      {mode === "register" ? (
        <div onBlur={() => onTouch("confirm")}>
          <TextField
            {...fieldView(pending, mismatch ?? need("confirm", t("loc.ui.login.confirm_need")))}
            type="password"
            icon="lock"
            label={t("loc.ui.login.confirm_password")}
            hint={t("loc.ui.login.confirm_hint")}
            autoComplete="new-password"
            value={draft.confirm}
            onChange={(v) => onPatch({ confirm: v })}
          />
        </div>
      ) : null}
    </>
  );
}

function Messages({ notice, error }: { readonly notice: string | null | undefined; readonly error: AccountError | null }): ReactElement {
  return (
    <>
      {notice != null ? (
        <p className="acct-note" role="status">
          {notice}
        </p>
      ) : null}
      {error !== null ? (
        <p className="acct-error" role="alert">
          {lookupCopy(error.copyKey)}
        </p>
      ) : null}
    </>
  );
}

interface AgreementLineProps {
  readonly agreement: AgreementView;
  readonly agreed: boolean;
  readonly onAgree: (agreed: boolean) => void;
  readonly onRetry?: () => void;
}

/** 注册协议行（P2-B18）：勾选“我已阅读并同意”，点《用户协议》就地展开正文；协议取不到时给重试。 */
function AgreementLine({ agreement, agreed, onAgree, onRetry }: AgreementLineProps): ReactElement {
  const [open, setOpen] = useState(false);
  const ready = agreement.phase === "ready" ? agreement : null;
  return (
    <div className="acct-agreement">
      <div className="acct-agreement__line">
        <Checkbox label={t("loc.ui.login.agree")} checked={agreed} onChange={onAgree} />
        <button type="button" className="acct-link" aria-expanded={open} disabled={ready === null} onClick={() => setOpen((v) => !v)}>
          {t("loc.ui.login.agreement_link")}
        </button>
        {ready !== null ? <span className="acct-agreement__version">{t("loc.ui.login.agreement_version", { version: String(ready.version) })}</span> : null}
      </div>
      {agreement.phase === "error" ? (
        <p className="acct-agreement__error" role="alert">
          {t("loc.ui.login.agreement_error")}
          {onRetry ? (
            <button type="button" className="acct-link" onClick={onRetry}>
              {t("loc.ui.login.agreement_retry")}
            </button>
          ) : null}
        </p>
      ) : null}
      {open && ready !== null ? (
        <div className="acct-agreement__body" data-testid="acct-agreement-body" tabIndex={0}>
          {lookupCopy(ready.documentKey)}
        </div>
      ) : null}
    </div>
  );
}

// UI-ACC-002 登录与注册表单。输入检查只做“填了没有、两次一致、勾选协议”，格式与可用性以服务端返回为准。
export function LoginForm(props: LoginFormProps): ReactElement {
  const { mode, pending } = props;
  const [draft, setDraft] = useState<Draft>({ accountName: props.initial?.accountName ?? "", password: props.initial?.password ?? "", confirm: "", agreed: false });
  const [remember, setRemember] = useState(props.initial?.remember ?? false);
  const [touched, setTouched] = useState<ReadonlySet<string>>(new Set());
  const [attempted, setAttempted] = useState(false);
  const agreement: AgreementView = props.agreement ?? { phase: "loading" };
  const patch = (p: Partial<Draft>): void => setDraft((d) => ({ ...d, ...p }));
  // 点过“进入游戏”（即使还填不全、按钮是待填写态）之后，所有必填的空字段都显示提示。
  const markAttempt = (e: MouseEvent<HTMLElement>): void => {
    if (e.target instanceof Element && e.target.closest(".ui-button--hero") !== null) setAttempted(true);
  };

  if (props.view === "loading") return <StateView state={{ view: "loading" }} />;

  const mismatchShown = mode === "register" && touched.has("confirm") && draft.confirm !== "";
  const reason = invalidReason(mode, draft, mismatchShown, agreement);
  const submit = submitState(props, reason.text);
  const label = mode === "login" ? t("loc.ui.login.submit_login") : t("loc.ui.login.submit_register");
  const extra = mode === "login" ? { remember } : agreement.phase === "ready" ? { agreementVersion: agreement.version } : {};
  return (
    <div className="acct-form" onKeyDown={pressPrimaryOnEnter} onClickCapture={markAttempt}>
      <AuthFields mode={mode} pending={pending} draft={draft} touched={touched} attempted={attempted} onTouch={(n) => setTouched((s) => new Set(s).add(n))} onPatch={patch} />
      <div className="acct-terms">
        {mode === "login" ? (
          <Checkbox label={t("loc.ui.login.remember")} checked={remember} onChange={setRemember} />
        ) : (
          <AgreementLine agreement={agreement} agreed={draft.agreed} onAgree={(v) => patch({ agreed: v })} {...(props.onAgreementRetry ? { onRetry: props.onAgreementRetry } : {})} />
        )}
        {mode === "login" ? (
          <button type="button" className="acct-link" disabled={pending} onClick={() => props.onModeChange("register")}>
            {t("loc.ui.login.to_register")}
          </button>
        ) : null}
      </div>
      <Messages notice={props.notice} error={props.error} />
      <Button
        {...submit}
        size="hero"
        hotkey="Enter"
        hideNote={reason.inline && submit.state === "disabled" && props.blockedReason === null}
        label={label}
        onPress={(requestId) => props.onSubmit({ mode, accountName: draft.accountName, password: draft.password, requestId, ...extra })}
      />
      {props.after}
      {mode === "register" ? (
        <button type="button" className="acct-link" disabled={pending} onClick={() => props.onModeChange("login")}>
          {t("loc.ui.login.to_login")}
        </button>
      ) : null}
    </div>
  );
}
