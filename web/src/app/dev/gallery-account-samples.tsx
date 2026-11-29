import type { ReactNode } from "react";
import { ErrorCode } from "../../gen/shj/v1/common_pb";
import { t } from "../../i18n";
import { makeAccountError } from "../../state/account";
import { TextField } from "../../ui";
import { LoginForm, type LoginFormProps } from "../account/LoginForm";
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
