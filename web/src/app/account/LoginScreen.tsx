import { accountCopy, ta } from "../../i18n/account";
import { useCallback, useEffect, useRef, useState, useSyncExternalStore, type ReactElement } from "react";
import { t } from "../../i18n";
import type { AccountAction, AccountError, AccountStore } from "../../state/account";
import type { UiTelemetry } from "../../telemetry/ui-events";
import { Frame } from "../../ui";
import { AccountBrand } from "./AccountBrand";
import { AnnouncementBoard } from "./AnnouncementBoard";
import { KeyArtBackdrop } from "./KeyArtBackdrop";
import { defaultServerId, type AnnouncementListView, type ServerListView } from "./login-data";
import { toAnnouncementList, toServerList } from "./portal-views";
import { browserStorage, clearRememberedAccount, readRememberedAccount, writeRememberedAccount, type KeyValueStorage } from "./remembered-account";
import { ServerPicker } from "./ServerPicker";
import { LoginForm, type AgreementView, type AuthMode, type LoginSubmit } from "./LoginForm";
import { ErrorCode } from "../../protocol/enums";
import { useFitScale } from "./useFitScale";
import { LogoSweep } from "./Ambience";
import { motionAttrs, useMotionState } from "./useMotionState";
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
  /** 区服列表与公告：协议（P2-B18）到位前由调用方注入，不给就用假数据。 */
  readonly servers?: ServerListView;
  readonly announcements?: AnnouncementListView;
  /** 客户端版本号，显示在左下角。 */
  readonly version?: string;
  /** 记住账号用的存储；null 表示不可用。默认浏览器本地存储。 */
  readonly storage?: KeyValueStorage | null;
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
  if (registered && !(await store.register(s.accountName, s.password, s.agreementVersion ?? 0))) return { ok: false, registered: false };
  return { ok: await store.login(s.accountName, s.password), registered };
}

/** 注册页的协议（P2-B18）：第一次进注册页时向服务端取；reload 用于重试与“协议已更新”后重取。 */
function useAgreement(store: AccountStore, active: boolean): { readonly view: AgreementView | undefined; readonly reload: () => void } {
  const [view, setView] = useState<AgreementView | undefined>(undefined);
  const [round, setRound] = useState(0);
  const wanted = active || round > 0;
  useEffect(() => {
    if (!wanted) return undefined;
    let live = true;
    setView({ phase: "loading" });
    void store.registrationAgreement().then((a) => {
      if (live) setView(a === null ? { phase: "error" } : { phase: "ready", version: a.version, documentKey: a.documentKey });
    });
    return () => {
      live = false;
    };
  }, [store, wanted, round]);
  return { view, reload: useCallback(() => setRound((n) => n + 1), []) };
}

type ListView = { readonly view: "loading" } | { readonly view: "error" } | { readonly view: "ready" };
const LOADING = { view: "loading" } as const;
const FAILED = { view: "error" } as const;

/** 登录前就要的服务端列表（区服、公告，P2-B18）：打开时取一次，失败显示错误，重试再取。给了 fixed（样张、预览）就不取。 */
function useRemoteList<R, V extends ListView>(fixed: V | undefined, load: () => Promise<R | null>, map: (r: R) => V): { readonly view: V | typeof LOADING | typeof FAILED; readonly reload: () => void } {
  const [view, setView] = useState<V | typeof LOADING | typeof FAILED>(() => fixed ?? LOADING);
  const [round, setRound] = useState(0);
  const latest = useRef({ load, map });
  latest.current = { load, map };
  useEffect(() => {
    if (fixed !== undefined) return undefined;
    let live = true;
    setView(LOADING);
    void latest.current.load().then((r) => {
      if (live) setView(r === null ? FAILED : latest.current.map(r));
    });
    return () => {
      live = false;
    };
  }, [fixed, round]);
  return { view, reload: useCallback(() => setRound((n) => n + 1), []) };
}

// UI-ACC-002：把登录表单接到账号状态层，并发界面埋点。
export function LoginScreen(props: LoginScreenProps): ReactElement {
  const { store, telemetry, now, initialMode = "login", version = "dev", prefetch } = props;
  const storage = props.storage === undefined ? browserStorage() : props.storage;
  const serverList = useRemoteList(props.servers, () => store.listServers(), (r) => toServerList(r, accountCopy));
  const noticeList = useRemoteList(props.announcements, () => store.listAnnouncements(), (r) => toAnnouncementList(r, accountCopy, Date.now()));
  const servers: ServerListView = serverList.view;
  const announcements: AnnouncementListView = noticeList.view;
  const [chosenServer, setServerId] = useState<string | null>(null);
  const serverId = chosenServer ?? (servers.view === "ready" ? defaultServerId(servers.servers) : null);
  const [remembered] = useState(() => readRememberedAccount(storage));
  const state = useSyncExternalStore(store.subscribe, store.get);
  const [mode, setMode] = useState<AuthMode>(initialMode);
  const [dismissed, setDismissed] = useState<AccountError | null>(null);
  const [registeredNotice, setRegisteredNotice] = useState(false);
  const agreement = useAgreement(store, mode === "register");
  const reloadAgreement = agreement.reload;
  const opened = useRef(now());
  const groupRef = useRef<HTMLDivElement>(null);
  const motion = useMotionState();
  useFitScale(groupRef);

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
      if (ok && s.mode === "login") {
        if (s.remember === true) writeRememberedAccount(storage, s.accountName);
        else clearRememberedAccount(storage);
      }
      const after = store.get().operation;
      if (outcome.registered && !ok) {
        // 注册已成功，只是自动登录没成功：切到登录页，账号名保留，提示请登录。
        setMode("login");
        setRegisteredNotice(true);
        if (after.status === "failed") setDismissed(after.error);
      }
      const code = !ok && after.status === "failed" ? after.error.code : 0;
      // 协议版本已过期（服务端换了新版本）：重取协议，玩家重新勾选后再注册。
      if (code === ErrorCode.ACCOUNT_AGREEMENT_REQUIRED) reloadAgreement();
      telemetry.emit({ name: "ui.action.resulted", action_id, request_id: s.requestId, result: ok ? "ok" : "error", error_code: code });
    },
    [store, telemetry, storage, prefetch, reloadAgreement],
  );

  const changeMode = (next: AuthMode): void => {
    setDismissed(failure);
    setRegisteredNotice(false);
    setMode(next);
  };

  const server = servers.view === "ready" ? (servers.servers.find((x) => x.id === serverId) ?? null) : null;
  const serverDown = mode === "login" && server?.status === "maintenance";
  const blockedReason =
    error !== null && BLOCKING.has(error.kind) ? t("loc.ui.login.blocked") : serverDown ? ta("loc.ui.login.server_maintenance") : null;
  const title = mode === "login" ? t("loc.ui.login.panel_login") : t("loc.ui.login.panel_register");

  return (
    <main className="acct-screen acct-screen--group" data-screen={LOGIN_SCREEN_ID} data-mode={mode} {...motionAttrs(motion)}>
      <KeyArtBackdrop variant="full" motion={motion} />
      <div className="acct-group" ref={groupRef}>
        <AccountBrand sweep={motion.motion ? <LogoSweep paused={motion.paused} /> : null} />
        <Frame variant="login" className="acct-card" data-mode={mode}>
          {mode === "register" ? <h2 className="acct-card__title">{title}</h2> : null}
          <LoginForm
            view="form"
            mode={mode}
            onModeChange={changeMode}
            {...(remembered !== null ? { initial: { accountName: remembered, password: "", remember: true } } : {})}
            pending={pending}
            error={error}
            notice={registeredNotice ? t("loc.ui.login.registered_please_login") : null}
            blockedReason={blockedReason}
            {...(agreement.view ? { agreement: agreement.view } : {})}
            onAgreementRetry={agreement.reload}
            after={
              mode === "login" ? (
                <>
                  <ServerPicker view={servers} selectedId={serverId} disabled={pending} onSelect={setServerId} onRetry={serverList.reload} />
                  <AnnouncementBoard view={announcements} onRetry={noticeList.reload} />
                </>
              ) : null
            }
            onSubmit={(s) => void submit(s)}
          />
        </Frame>
      </div>
      <footer className="acct-foot">{t("loc.ui.login.version", { version })}</footer>
    </main>
  );
}
