import { useCallback, useEffect, useRef, useState, useSyncExternalStore, type ReactElement } from "react";
import { t } from "../../i18n";
import type { AccountAction, AccountError, AccountStore } from "../../state/account";
import type { UiTelemetry } from "../../telemetry/ui-events";
import { Frame } from "../../ui";
import { AccountBrand } from "./AccountBrand";
import { KeyArtBackdrop } from "./KeyArtBackdrop";
import { LoginForm, type AuthMode, type LoginSubmit } from "./LoginForm";
import "./account.css";

export const LOGIN_SCREEN_ID = "UI-ACC-002";

interface LoginScreenProps {
  readonly store: AccountStore;
  readonly telemetry: UiTelemetry;
  readonly now: () => number;
  /** 打开时的标签（默认登录）；开发预览页用它直接看注册。 */
  readonly initialMode?: AuthMode;
  /** 提交后、等服务器回复时预取下一页（选角）的背景，进选角页不闪空白（总指挥 2026-12-02）；开发预览与测试不传。 */
  readonly prefetch?: () => void;
}

const AUTH_ACTIONS: ReadonlySet<AccountAction> = new Set(["login", "register", "takeover"]);
const ACTION_IDS: Readonly<Record<AuthMode, string>> = { login: "account.login", register: "account.register" };
/** 这两类错误再试也没用：整体禁用提交，直到玩家切换标签或刷新。 */
const BLOCKING: ReadonlySet<string> = new Set(["maintenance", "version"]);
/** 冻结与版本不兼容玩家自己无法恢复。 */
const UNRECOVERABLE: ReadonlySet<string> = new Set(["frozen", "version"]);

interface AuthOutcome {
  readonly ok: boolean;
  /** 本次提交里注册已成功（之后的登录可能失败）。 */
  readonly registered: boolean;
}

async function authenticate(store: AccountStore, s: LoginSubmit): Promise<AuthOutcome> {
  const registered = s.mode === "register";
  if (registered && !(await store.register(s.accountName, s.password))) return { ok: false, registered: false };
  return { ok: await store.login(s.accountName, s.password), registered };
}

// UI-ACC-002：把登录表单接到账号状态层，并发界面埋点。
export function LoginScreen({ store, telemetry, now, initialMode = "login", prefetch }: LoginScreenProps): ReactElement {
  const state = useSyncExternalStore(store.subscribe, store.get);
  const [mode, setMode] = useState<AuthMode>(initialMode);
  const [dismissed, setDismissed] = useState<AccountError | null>(null);
  const [registeredNotice, setRegisteredNotice] = useState(false);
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
      setRegisteredNotice(false);
      prefetch?.();
      const outcome = await authenticate(store, s);
      const ok = outcome.ok;
      const after = store.get().operation;
      if (outcome.registered && !ok) {
        // 注册已成功，只是自动登录没成功：切到登录页，账号名保留，提示请登录。
        setMode("login");
        setRegisteredNotice(true);
        if (after.status === "failed") setDismissed(after.error);
      }
      const code = !ok && after.status === "failed" ? after.error.code : 0;
      telemetry.emit({ name: "ui.action.resulted", action_id, request_id: s.requestId, result: ok ? "ok" : "error", error_code: code });
    },
    [store, telemetry, prefetch],
  );

  const changeMode = (next: AuthMode): void => {
    setDismissed(failure);
    setRegisteredNotice(false);
    setMode(next);
  };

  return (
    <main className="acct-screen" data-screen={LOGIN_SCREEN_ID}>
      <KeyArtBackdrop variant="full" />
      <div className="acct-column">
        <AccountBrand />
        <Frame variant="glass" className="acct-card">
          <LoginForm
            view="form"
            mode={mode}
            onModeChange={changeMode}
            pending={pending}
            error={error}
            notice={registeredNotice ? t("loc.ui.login.registered_please_login") : null}
            blockedReason={error !== null && BLOCKING.has(error.kind) ? t("loc.ui.login.blocked") : null}
            onSubmit={(s) => void submit(s)}
          />
        </Frame>
      </div>
    </main>
  );
}
