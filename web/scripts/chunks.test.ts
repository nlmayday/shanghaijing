import { fileURLToPath } from "node:url";
import { build, type Rollup } from "vite";
import { describe, expect, it } from "vitest";

const webRoot = fileURLToPath(new URL("..", import.meta.url));

async function buildChunks(): Promise<Rollup.OutputChunk[]> {
  const out = (await build({
    root: webRoot,
    configFile: fileURLToPath(new URL("../vite.config.ts", import.meta.url)),
    logLevel: "silent",
    build: { write: false, emptyOutDir: false },
  })) as Rollup.RollupOutput | Rollup.RollupOutput[];
  const outputs = Array.isArray(out) ? out : [out];
  return outputs.flatMap((o) => o.output.filter((c): c is Rollup.OutputChunk => c.type === "chunk"));
}

const owns = (chunk: Rollup.OutputChunk, pathPart: string): boolean =>
  Object.keys(chunk.modules).some((id) => id.includes(pathPart));

describe("构建分包", () => {
  it("首屏入口、世界模块、面板各自独立成包", async () => {
    const chunks = await buildChunks();
    const entry = chunks.filter((c) => c.isEntry);
    expect(entry).toHaveLength(1);
    const [main] = entry;
    if (!main) throw new Error("没有入口分包");

    const world = chunks.find((c) => c.isDynamicEntry && owns(c, "/src/world/WorldPage.tsx"));
    const panel = chunks.find((c) => c.isDynamicEntry && c.facadeModuleId?.includes("/src/app/panels/demo/"));
    expect(world, "世界模块分包").toBeDefined();
    expect(panel, "占位面板分包").toBeDefined();

    expect(owns(main, "/src/world/")).toBe(false);
    expect(owns(main, "/src/app/panels/")).toBe(false);
    expect(owns(main, "/src/app/dev/")).toBe(false);
    expect(owns(main, "/pixi.js")).toBe(false);
  }, 60_000);

  it("模拟世界源不进正式构建；进入世界的装配与 protobuf 运行时不进首屏（P1-C16）", async () => {
    const chunks = await buildChunks();
    expect(chunks.flatMap((c) => Object.keys(c.modules)).filter((id) => id.includes("/src/world/mock-feed"))).toEqual([]);
    const main = chunks.find((c) => c.isEntry);
    if (!main) throw new Error("没有入口分包");
    expect(owns(main, "/src/world/enter-session")).toBe(false);
    expect(owns(main, "/@bufbuild/protobuf/")).toBe(false);
    expect(owns(main, "/src/gen/")).toBe(false);
    const enter = chunks.find((c) => owns(c, "/src/world/enter-session.ts"));
    expect(enter, "进入世界装配分包").toBeDefined();
  }, 60_000);

  // 总指挥 2026-12-29：本机试验场的“进入试验场”入口只在 make range 的开发服务里有，正式包里既没有入口也没有这段代码。
  it("试验场入口（range-entry、/range/v1/enter）不进正式构建", async () => {
    const chunks = await buildChunks();
    expect(chunks.flatMap((c) => Object.keys(c.modules)).filter((id) => /\/src\/app\/account\/(range-entry|RangeEntry)/u.test(id))).toEqual([]);
    expect(chunks.filter((c) => c.code.includes("/range/v1/enter")).map((c) => c.fileName)).toEqual([]);
  }, 60_000);

  it("测试用假服务器、假时钟和测试文件不进正式构建", async () => {
    const chunks = await buildChunks();
    const leaked = chunks.flatMap((c) => Object.keys(c.modules)).filter((id) => /\/src\/.*\/testing\/|\.test\.tsx?$/u.test(id));
    expect(leaked).toEqual([]);
  }, 60_000);

  it("e2e 用的只读调试对象（window.__shjDebug，P1-C14）不进正式构建", async () => {
    const chunks = await buildChunks();
    const modules = chunks.flatMap((c) => Object.keys(c.modules)).filter((id) => /\/src\/world\/debug-(probe|attach)\.ts$/u.test(id));
    expect(modules).toEqual([]);
    expect(chunks.filter((c) => c.code.includes("__shjDebug")).map((c) => c.fileName)).toEqual([]);
  }, 60_000);
});
