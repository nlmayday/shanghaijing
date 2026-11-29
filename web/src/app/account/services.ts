import { MANIFEST_FILE, PACK_BASE } from "../../assets/runtime";
import { createAccountStoreWiring, type AccountStore } from "../../state/account";
import { createBufferedTelemetry, type UiTelemetry } from "../../telemetry/ui-events";
import { browserOrientation, type OrientationSource } from "./OrientationGuard";
import { createBrowserProbes, type StartupProbes } from "./startup";

export interface AccountServices {
  readonly store: AccountStore;
  readonly probes: StartupProbes;
  readonly telemetry: UiTelemetry;
  readonly orientation: OrientationSource;
  readonly now: () => number;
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
  const clientBuild = __SHJ_ASSET_BUILD__ ?? "dev";
  const call: typeof fetch = (input, init) => fetch(input, init);
  services = {
    store: createAccountStoreWiring({ baseUrl, clientBuild, fetch: call }),
    probes: createBrowserProbes({
      fetch: call,
      baseUrl,
      manifestUrl: `${PACK_BASE}${MANIFEST_FILE}`,
      expectedBuild: __SHJ_ASSET_BUILD__,
    }),
    telemetry: createBufferedTelemetry(),
    orientation: browserOrientation(),
    now: () => Date.now(),
  };
  return services;
}
