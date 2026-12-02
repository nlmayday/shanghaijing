import type { ReactNode } from "react";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { t } from "../../i18n";
import { makeAccountError } from "../../state/account";
import { Checkbox, TextField } from "../../ui";
import { LoginForm, type LoginFormProps } from "../account/LoginForm";
import { AnnouncementBoard } from "../account/AnnouncementBoard";
import { fakeAnnouncements, fakeServers, type ServerListView } from "../account/login-data";
import { ServerPicker } from "../account/ServerPicker";
import { StartupCheckView, type StartupStep } from "../account/StartupCheckView";
import type { SampleState } from "./gallery-samples";

// 账号界面与输入框的样张：每种状态一个。

const noop = (): void => undefined;
const SAMPLE_PW = "sample-pass";

export function textFieldSample(state: SampleState): ReactNode {
  const label = t("loc.ui.login.account");
  const common = { label, onChange: noop };
  switch (state) {
    case "loading":
      return <TextField {...common} view="loading" value="" />;
    case "empty":
      return <TextField {...common} view="ready" value="" hint={t("loc.ui.login.account_hint")} />;
    case "error":
      return <TextField {...common} view="error" value="alice" errorText={t("loc.err.account_name_taken")} />;
    case "disabled":
      return <TextField {...common} view="disabled" value="alice" disabledReason={t("loc.ui.login.blocked")} />;
    default:
      return <TextField {...common} view="ready" value="alice" />;
  }
}

const STARTUP_STEPS: Readonly<Record<string, StartupStep>> = {
  loading: { step: "checking" },
  empty: { step: "idle" },
  ready: { step: "passed" },
  error: { step: "failed", kind: "assets" },
  disabled: { step: "failed", kind: "maintenance" },
};

export function startupSample(state: SampleState): ReactNode {
  const step = STARTUP_STEPS[state] ?? { step: "idle" };
  return (
    <div className="gallery-screen">
      <StartupCheckView state={step} onRetry={noop} onReload={noop} />
    </div>
  );
}

const LOGIN_BASE: LoginFormProps = {
  view: "form",
  mode: "login",
  onModeChange: noop,
  pending: false,
  error: null,
  blockedReason: null,
  onSubmit: noop,
};

function loginProps(state: SampleState): LoginFormProps {
  const filled = { accountName: "alice", password: SAMPLE_PW };
  switch (state) {
    case "loading":
      return { ...LOGIN_BASE, view: "loading" };
    case "empty":
      return LOGIN_BASE;
    case "error":
      return { ...LOGIN_BASE, initial: filled, error: makeAccountError(ErrorCode.AUTH_INVALID_CREDENTIALS, [], false) };
    case "disabled":
      return {
        ...LOGIN_BASE,
        initial: filled,
        error: makeAccountError(ErrorCode.MAINTENANCE, [], false),
        blockedReason: t("loc.ui.login.blocked"),
      };
    default:
      return { ...LOGIN_BASE, initial: filled };
  }
}

export function loginSample(state: SampleState): ReactNode {
  return (
    <div className="gallery-screen">
      <div className="acct-card">
        <LoginForm {...loginProps(state)} />
      </div>
    </div>
  );
}

/** 勾选框：加载按“提交中不可改”显示为禁用，其余四态各一。 */
export function checkboxSample(state: SampleState): ReactNode {
  const label = t("loc.ui.login.remember");
  switch (state) {
    case "loading":
      return <Checkbox label={label} checked={false} onChange={noop} disabledReason={t("loc.ui.login.blocked")} />;
    case "empty":
      return <Checkbox label={label} checked={false} onChange={noop} />;
    case "error":
      return <Checkbox label={t("loc.ui.login.agree", { version: "1.0" })} checked={false} onChange={noop} errorText={t("loc.ui.login.need_agree")} />;
    case "disabled":
      return <Checkbox label={label} checked onChange={noop} disabledReason={t("loc.ui.login.blocked")} />;
    default:
      return <Checkbox label={label} checked onChange={noop} />;
  }
}

function serverView(state: SampleState): ServerListView {
  switch (state) {
    case "loading":
      return { view: "loading" };
    case "empty":
      return { view: "ready", servers: [] };
    case "error":
      return { view: "error" };
    default:
      return fakeServers();
  }
}

export function serverPickerSample(state: SampleState): ReactNode {
  return (
    <div className="gallery-screen">
      <div className="acct-card">
        <ServerPicker view={serverView(state)} selectedId={state === "empty" ? null : "s1"} disabled={state === "disabled"} onSelect={noop} onRetry={noop} />
      </div>
    </div>
  );
}

export function announcementSample(state: SampleState): ReactNode {
  const view =
    state === "loading" ? ({ view: "loading" } as const) : state === "empty" ? ({ view: "ready", items: [] } as const) : state === "error" ? ({ view: "error" } as const) : fakeAnnouncements();
  return (
    <div className="gallery-screen">
      <AnnouncementBoard view={view} onRetry={noop} />
    </div>
  );
}
