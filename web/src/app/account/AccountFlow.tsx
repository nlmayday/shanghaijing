import { useCallback, useEffect, useRef, useState, useSyncExternalStore, type ReactElement, type ReactNode } from "react";
import { prefetchRosterBackdrop } from "./KeyArtBackdrop";
import type { AccountStore } from "../../state/account";
import type { UiTelemetry } from "../../telemetry/ui-events";
import { LoginScreen } from "./LoginScreen";
import { OrientationGuard, type OrientationSource } from "./OrientationGuard";
import { StartupCheckView, type StartupStep } from "./StartupCheckView";
import { runStartupCheck, type StartupFailureKind, type StartupProbes } from "./startup";

export const STARTUP_SCREEN_ID = "UI-ACC-001";

export interface AccountFlowProps {
  readonly store: AccountStore;
  readonly probes: StartupProbes;
  readonly telemetry: UiTelemetry;
  readonly now: () => number;
  readonly orientation: OrientationSource;
  readonly onReload?: () => void;
  /** 客户端构建标识，显示为登录页的版本号。 */
  readonly version?: string;
  /** 登录成功之后显示的内容（选角等，C04 起）。 */
  readonly children: ReactNode;
}

const reloadPage = (): void => window.location.reload();

function loadedState(kind: StartupFailureKind | null): "ready" | "error" | "disabled" {
  if (kind === null) return "ready";
  return kind === "maintenance" || kind === "version" ? "disabled" : "error";
}

// 启动检查（UI-ACC-001）通过后进入登录（UI-ACC-002）；已有会话时直接显示后续内容。整个流程竖屏只显示旋转提示。
export function AccountFlow(props: AccountFlowProps): ReactElement {
  const { store, probes, telemetry, now, orientation, children } = props;
  const [step, setStep] = useState<StartupStep>({ step: "checking" });
  const session = useSyncExternalStore(store.subscribe, () => store.get().session);
  const runId = useRef(0);

  const check = useCallback(async (): Promise<void> => {
    const id = (runId.current += 1);
    const startedAt = now();
    setStep({ step: "checking" });
    const outcome = await runStartupCheck(probes);
    if (id !== runId.current) return;
    const kind = outcome.status === "failed" ? outcome.kind : null;
    telemetry.emit({ name: "ui.screen.loaded", screen_id: STARTUP_SCREEN_ID, load_ms: now() - startedAt, state: loadedState(kind), cache: "none" });
    if (kind !== null) {
      telemetry.emit({ name: "ui.error.presented", error_code: 0, recoverable: kind !== "version", retry_shown: kind !== "version" });
      setStep({ step: "failed", kind });
      return;
    }
    store.restore();
    setStep({ step: "passed" });
  }, [now, probes, store, telemetry]);

  useEffect(() => {
    telemetry.emit({ name: "ui.screen.opened", screen_id: STARTUP_SCREEN_ID, entry: "launch", navigation_id: `nav-${now()}` });
    void check();
    // 只在挂载时检查一次，重试由按钮触发。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  let content: ReactElement | ReactNode;
  if (step.step !== "passed") {
    content = <StartupCheckView state={step} onRetry={() => void check()} onReload={props.onReload ?? reloadPage} />;
  } else if (session.status === "anonymous") {
      content = <LoginScreen store={store} telemetry={telemetry} now={now} prefetch={prefetchRosterBackdrop} {...(props.version !== undefined ? { version: props.version } : {})} />;
  } else {
    content = children;
  }
  return <OrientationGuard source={orientation}>{content}</OrientationGuard>;
}
