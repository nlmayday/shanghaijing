import { parseManifest } from "../../assets/manifest";

// UI-ACC-001 启动检查：构建版本与资源清单、服务状态。
export type StartupFailureKind = "version" | "maintenance" | "unavailable" | "assets";

export type StartupOutcome = { readonly status: "ok" } | { readonly status: "failed"; readonly kind: StartupFailureKind };

export type AssetProbe = "ok" | "stale" | "failed";
export type ServiceProbe = "ok" | "maintenance" | "unavailable";

export interface StartupProbes {
  readonly assets: () => Promise<AssetProbe>;
  readonly service: () => Promise<ServiceProbe>;
}

async function settle<T>(probe: () => Promise<T>, fallback: T): Promise<T> {
  try {
    return await probe();
  } catch {
    return fallback;
  }
}

/** 并行探测；多项失败时按 维护 > 版本 > 服务不可用 > 资源失败 取最该告诉玩家的一项。 */
export async function runStartupCheck(probes: StartupProbes): Promise<StartupOutcome> {
  const [assets, service] = await Promise.all([
    settle<AssetProbe>(probes.assets, "failed"),
    settle<ServiceProbe>(probes.service, "unavailable"),
  ]);
  if (service === "maintenance") return { status: "failed", kind: "maintenance" };
  if (assets === "stale") return { status: "failed", kind: "version" };
  if (service === "unavailable") return { status: "failed", kind: "unavailable" };
  if (assets === "failed") return { status: "failed", kind: "assets" };
  return { status: "ok" };
}

export interface BrowserProbeOptions {
  readonly fetch: typeof fetch;
  readonly baseUrl: string;
  readonly manifestUrl: string;
  /** 客户端构建时记下的资源包标识；null 表示不比对。 */
  readonly expectedBuild: string | null;
}

/** 服务状态探测地址：与账号接口同源的 GET /healthz，200 正常、503 维护（待 B 线确认，见任务报告）。 */
export const HEALTH_PATH = "/healthz";

export function createBrowserProbes(options: BrowserProbeOptions): StartupProbes {
  return {
    async assets() {
      try {
        const res = await options.fetch(options.manifestUrl, { cache: "no-cache" });
        if (!res.ok) return "failed";
        const manifest = parseManifest(await res.json());
        if (options.expectedBuild !== null && manifest.build !== null && manifest.build !== options.expectedBuild) return "stale";
        return "ok";
      } catch {
        return "failed";
      }
    },
    async service() {
      try {
        const res = await options.fetch(`${options.baseUrl}${HEALTH_PATH}`, { cache: "no-store" });
        if (res.ok) return "ok";
        return res.status === 503 ? "maintenance" : "unavailable";
      } catch {
        return "unavailable";
      }
    },
  };
}
