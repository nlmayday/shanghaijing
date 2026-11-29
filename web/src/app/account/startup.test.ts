import { describe, expect, it } from "vitest";
import { createBrowserProbes, runStartupCheck, type AssetProbe, type ServiceProbe } from "./startup";

const probes = (assets: AssetProbe, service: ServiceProbe) => ({
  assets: async () => assets,
  service: async () => service,
});

describe("启动检查结果", () => {
  it("全部通过", async () => {
    expect(await runStartupCheck(probes("ok", "ok"))).toEqual({ status: "ok" });
  });
  it("维护优先于版本，版本优先于不可用，不可用优先于资源失败", async () => {
    expect(await runStartupCheck(probes("stale", "maintenance"))).toEqual({ status: "failed", kind: "maintenance" });
    expect(await runStartupCheck(probes("stale", "unavailable"))).toEqual({ status: "failed", kind: "version" });
    expect(await runStartupCheck(probes("failed", "unavailable"))).toEqual({ status: "failed", kind: "unavailable" });
    expect(await runStartupCheck(probes("failed", "ok"))).toEqual({ status: "failed", kind: "assets" });
  });
  it("探测抛错按对应项失败处理，不向外抛", async () => {
    const out = await runStartupCheck({
      assets: async () => {
        throw new Error("x");
      },
      service: async () => "ok",
    });
    expect(out).toEqual({ status: "failed", kind: "assets" });
  });
});

const json = (body: unknown, status = 200): Response => new Response(JSON.stringify(body), { status });

describe("浏览器探测", () => {
  const make = (handler: (url: string) => Response | Promise<Response>, expectedBuild: string | null = "b1") =>
    createBrowserProbes({
      fetch: (async (input: RequestInfo | URL) => handler(String(input))) as typeof fetch,
      baseUrl: "http://api",
      manifestUrl: "packs/manifest.json",
      expectedBuild,
    });

  it("资源清单构建号一致为 ok，不一致为 stale，读不到为 failed", async () => {
    expect(await make(() => json({ version: 1, build: "b1", entries: [] })).assets()).toBe("ok");
    expect(await make(() => json({ version: 1, build: "b2", entries: [] })).assets()).toBe("stale");
    expect(await make(() => json({}, 404)).assets()).toBe("failed");
    expect(
      await make(() => {
        throw new Error("offline");
      }).assets(),
    ).toBe("failed");
  });

  it("服务状态：200 为 ok，503 为维护，其他与断网为不可用", async () => {
    expect(await make(() => json({})).service()).toBe("ok");
    expect(await make(() => json({}, 503)).service()).toBe("maintenance");
    expect(await make(() => json({}, 500)).service()).toBe("unavailable");
    expect(
      await make(() => {
        throw new Error("offline");
      }).service(),
    ).toBe("unavailable");
  });
});
