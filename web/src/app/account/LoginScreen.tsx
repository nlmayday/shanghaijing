import { useCallback, useEffect, useRef, useState, useSyncExternalStore, type ReactElement } from "react";
import { t } from "../../i18n";
import type { AccountAction, AccountError, AccountStore } from "../../state/account";
import type { UiTelemetry } from "../../telemetry/ui-events";
import { LoginForm, type AuthMode, type LoginSubmit } from "./LoginForm";
import "./account.css";

export const LOGIN_SCREEN_ID = "UI-ACC-002";

interface LoginScreenProps {
  readonly store: AccountStore;
  readonly telemetry: UiTelemetry;
  readonly now: () => number;
}

const AUTH_ACTIONS: ReadonlySet<AccountAction> = new Set(["login", "register"]);
const ACTION_IDS: Readonly<Record<AuthMode, string>> = { login: "account.login", register: "account.register" };
/** 这两类错误再试也没用：整体禁用提交，直到玩家切换标签或刷新。 */
const BLOCKING: ReadonlySet<string> = new Set(["maintenance", "version"]);
/** 冻结与版本不兼容玩家自己无法恢复。 */
const UNRECOVERABLE: ReadonlySet<string> = new Set(["frozen", "version"]);

async function authenticate(store: AccountStore, s: LoginSubmit): Promise<boolean> {
  if (s.mode === "register" && !(await store.register(s.accountName, s.password))) return false;
  return store.login(s.accountName, s.password);
}

// UI-ACC-002：把登录表单接到账号状态层，并发界面埋点。
export function LoginScreen({ store, telemetry, now }: LoginScreenProps): ReactElement {
  const state = useSyncExternalStore(store.subscribe, store.get);
  const [mode, setMode] = useState<AuthMode>("login");
  const [dismissed, setDismissed] = useState<AccountError | null>(null);
  const opened = useRef(now());

  useEffect(() => {
    telemetry.emit({ name: "ui.screen.opened", screen_id: LOGIN_SCREEN_ID, entry: "startup", navigation_id: `nav-${opened.current}` });
    telemetry.emit({ name: "ui.screen.loaded", screen_id: LOGIN_SCREEN_ID, load_ms: now() - opened.current, state: "ready", cache: "none" });
    // 只在界面打开时发一次。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const op = state.operation;
  const pending = op.status === "pending" && AUTH_ACTIONS.has(op.action);
  const failure = op.status === "failed" && AUTH_ACTIONS.has(op.action) ? op.error : null;
  const error = failure !== null && failure !== dismissed ? failure : null;

  useEffect(() => {
    if (error === null) return;
    telemetry.emit({
      name: "ui.error.presented",
      error_code: error.code,
      recoverable: !UNRECOVERABLE.has(error.kind),
      retry_shown: !BLOCKING.has(error.kind),
    });
  }, [error, telemetry]);

  const submit = useCallback(
    async (s: LoginSubmit): Promise<void> => {
      const action_id = ACTION_IDS[s.mode];
      telemetry.emit({ name: "ui.action.submitted", screen_id: LOGIN_SCREEN_ID, action_id, request_id: s.requestId });
      const ok = await authenticate(store, s);
      const after = store.get().operation;
      const code = !ok && after.status === "failed" ? after.error.code : 0;
      telemetry.emit({ name: "ui.action.resulted", action_id, request_id: s.requestId, result: ok ? "ok" : "error", error_code: code });
    },
    [store, telemetry],
  );

  const changeMode = (next: AuthMode): void => {
    setDismissed(failure);
    setMode(next);
  };

  return (
    <main className="acct-screen" data-screen={LOGIN_SCREEN_ID}>
      <h1 className="acct-title">{t("loc.ui.login.title")}</h1>
      <div className="acct-card">
        <LoginForm
          view="form"
          mode={mode}
          onModeChange={changeMode}
          pending={pending}
          error={error}
          blockedReason={error !== null && BLOCKING.has(error.kind) ? t("loc.ui.login.blocked") : null}
          onSubmit={(s) => void submit(s)}
        />
      </div>
    </main>
  );
}
