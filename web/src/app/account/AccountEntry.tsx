import {
  lazy,
  Suspense,
  useEffect,
  useMemo,
  useState,
  type ReactElement,
} from "react";
import { t } from "../../i18n";
import { AccountFlow } from "./AccountFlow";
import { enterWorldFlow } from "./enter-world";
import { browserOrientation, OrientationGuard } from "./OrientationGuard";
import { logoutRequested, sessionEndedRequested } from "./session-ended";
import { StartupCheckView } from "./StartupCheckView";
import { currentDisplayVersion } from "./build-version";
import type { AccountServices } from "./services";

// 登录之后的内容（顶号确认、选角、创建）是单独的面板分包；账号服务（HTTP 客户端、协议运行时、状态层）
// 是单独的会话分包。两者都不进首屏脚本：首屏只含启动检查、登录表单与它们的控件。
const RosterPanel = lazy(() => import("../panels/roster/RosterPanel"));
// 本机试验场入口（P1-D15 配套）：只在 make range 的开发服务里有；其他构建里 __SHJ_RANGE__ 为 false，这段与它的分包一起被去掉。
const RangeEntry = __SHJ_RANGE__ ? lazy(() => import("./RangeEntry")) : null;
const loadServices = (): Promise<AccountServices> =>
  import("./services").then((m) => m.getAccountServices());

type Loaded =
  | { readonly status: "loading" }
  | { readonly status: "failed" }
  | { readonly status: "ready"; readonly services: AccountServices };

// 首屏入口：加载会话分包 → 启动检查 → 登录或注册 → 顶号确认与选角。
export function AccountEntry(): ReactElement {
  const orientation = useMemo(() => browserOrientation(), []);
  const [loaded, setLoaded] = useState<Loaded>({ status: "loading" });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let live = true;
    setLoaded({ status: "loading" });
    loadServices().then(
      (services) => {
        if (!live) return;
        // 从世界页被顶号、登录失效回来：本地结束会话，显示登录页而不是选角页。
        if (sessionEndedRequested(window.location.hash)) {
          services.store.endSession();
          window.history.replaceState(null, "", "#/");
        } else if (logoutRequested(window.location.hash)) {
          // 系统菜单的切换账号与退出游戏：服务端注销后回登录页（注销失败也在本地结束会话）。
          void services.store
            .logout()
            .finally(() => services.store.endSession());
          window.history.replaceState(null, "", "#/");
        }
        setLoaded({ status: "ready", services });
      },
      () => live && setLoaded({ status: "failed" }),
    );
    return () => {
      live = false;
    };
  }, [attempt]);

  if (loaded.status !== "ready") {
    const state =
      loaded.status === "failed"
        ? ({ step: "failed", kind: "assets" } as const)
        : ({ step: "checking" } as const);
    return (
      <OrientationGuard source={orientation}>
        <StartupCheckView
          state={state}
          onRetry={() => setAttempt((n) => n + 1)}
          onReload={() => window.location.reload()}
        />
      </OrientationGuard>
    );
  }
  const { store, probes, telemetry, now, baseUrl, clientBuild } =
    loaded.services;
  return (
    <>
      {RangeEntry !== null ? (
        <Suspense fallback={null}>
          <RangeEntry baseUrl={baseUrl} clientBuild={clientBuild} now={now} />
        </Suspense>
      ) : null}
      <AccountFlow
        store={store}
        probes={probes}
        telemetry={telemetry}
        now={now}
        orientation={orientation}
        version={currentDisplayVersion(clientBuild)}
      >
        <Suspense
          fallback={
            <div className="app-message">{t("loc.ui.app.loading")}</div>
          }
        >
          <RosterPanel
            store={store}
            telemetry={telemetry}
            now={now}
            onEnterWorld={(characterId) =>
              enterWorldFlow({ store, characterId, baseUrl, clientBuild, now })
            }
          />
        </Suspense>
      </AccountFlow>
    </>
  );
}
