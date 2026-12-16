import { MANIFEST_FILE, packBase } from "../../assets/runtime";
import { createAccountStoreWiring, type AccountStore } from "../../state/account";
import { createBufferedTelemetry, type UiTelemetry } from "../../telemetry/ui-events";
import { createBrowserProbes, type StartupProbes } from "./startup";

export interface AccountServices {
  readonly store: AccountStore;
  readonly probes: StartupProbes;
  readonly telemetry: UiTelemetry;
  readonly now: () => number;
  /** 进入世界用：接口地址（空为同源）与客户端构建标识。 */
  readonly baseUrl: string;
  readonly clientBuild: string;
}

/** 接口地址：构建时由 VITE_SHJ_API_BASE 给出，默认与页面同源。 */
function apiBase(): string {
  const raw: unknown = import.meta.env["VITE_SHJ_API_BASE"];
  return typeof raw === "string" ? raw.replace(/\/+$/u, "") : "";
}

let services: AccountServices | null = null;

/** 浏览器里的默认接线，进程内只建一次。 */
export function getAccountServices(): AccountServices {
  if (services !== null) return services;
  const baseUrl = apiBase();
  const assetBuild = __SHJ_ASSET_BUILD__;
  const clientBuild = assetBuild ?? "dev";
  const call: typeof fetch = (input, init) => fetch(input, init);
  const store = createAccountStoreWiring({ baseUrl, clientBuild, fetch: call });
  const telemetry = createBufferedTelemetry();
  // 上报模块懒加载，不进首屏与登录前分包；登录前缓冲的事件拿到会话后补发。
  void import("../../telemetry/boot").then((m) => {
    const token = (): string | null => {
      const s = store.get().session;
      return s.status === "authenticated" ? s.token : null;
    };
    m.forwardEvents(telemetry, m.startClientTelemetry({ baseUrl, getToken: token }));
  }, () => undefined);
  services = {
    store,
    probes: createBrowserProbes({
      fetch: call,
      baseUrl,
      manifestUrl: `${packBase()}${MANIFEST_FILE}`,
      expectedBuild: assetBuild,
    }),
    telemetry,
    now: () => Date.now(),
    baseUrl,
    clientBuild,
  };
  return services;
}
