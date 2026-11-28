import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { checkBudget, type BudgetConfig, type BuildManifest } from "./check-budget.ts";

const fixturePath = fileURLToPath(new URL("./fixtures/budget-manifest.json", import.meta.url));
const scriptPath = fileURLToPath(new URL("./check-budget.ts", import.meta.url));
const loadFixture = (): BuildManifest => JSON.parse(readFileSync(fixturePath, "utf8")) as BuildManifest;

// 夹具里：首屏 = 入口 100000 + 共享 2000；世界 = 30000 + PixiJS 200000（共享块已算进首屏）；面板 = 10000。
const exact: BudgetConfig = {
  categories: [
    { id: "first-screen", match: ["index.html"], limitGzipBytes: 102000 },
    { id: "world", match: ["src/world/"], limitGzipBytes: 230000 },
    { id: "panel", match: ["src/app/panels/"], limitGzipBytes: 10000 },
    { id: "dev", match: ["src/app/dev/"], limitGzipBytes: null },
  ],
  forbiddenInFirstScreen: ["/pixi.js/", "/pixi.js@"],
};

const withLimit = (id: string, limit: number): BudgetConfig => ({
  ...exact,
  categories: exact.categories.map((c) => (c.id === id ? { ...c, limitGzipBytes: limit } : c)),
});

describe("包体积预算", () => {
  it("刚好等于预算时通过，并给出每个分包的大小与余量", () => {
    const report = checkBudget(loadFixture(), exact);
    expect(report.errors).toEqual([]);
    const byCat = Object.fromEntries(report.units.map((u) => [u.category, u]));
    expect(byCat["first-screen"]?.gzipBytes).toBe(102000);
    expect(byCat["world"]?.gzipBytes).toBe(230000);
    expect(byCat["panel"]?.gzipBytes).toBe(10000);
    expect(byCat["panel"]?.marginBytes).toBe(0);
  });

  it("某个分包超出预算 1 字节时失败并指出分包名", () => {
    const report = checkBudget(loadFixture(), withLimit("panel", 9999));
    expect(report.errors).toHaveLength(1);
    expect(report.errors[0]).toContain("src/app/panels/demo/DemoPanel.tsx");
    expect(report.errors[0]).toContain("assets/DemoPanel-d.js");
  });

  it("首屏超出 1 字节同样失败", () => {
    const report = checkBudget(loadFixture(), withLimit("first-screen", 101999));
    expect(report.errors.join("\n")).toContain("index.html");
  });

  it("首屏分包里出现 PixiJS 模块时失败", () => {
    const manifest = loadFixture();
    const entry = manifest.chunks[0];
    if (!entry) throw new Error("夹具缺入口");
    const tainted: BuildManifest = {
      ...manifest,
      chunks: [
        { ...entry, modules: [...entry.modules, "node_modules/.pnpm/pixi.js@8.6.6/node_modules/pixi.js/lib/app.mjs"] },
        ...manifest.chunks.slice(1),
      ],
    };
    const report = checkBudget(tainted, { ...exact, categories: exact.categories.map((c) => ({ ...c, limitGzipBytes: null })) });
    expect(report.errors.join("\n")).toMatch(/pixi\.js/u);
  });

  it("首屏静态导入链上间接带进 PixiJS 也失败", () => {
    const manifest = loadFixture();
    const tainted: BuildManifest = {
      ...manifest,
      chunks: manifest.chunks.map((c) => (c.isEntry ? { ...c, imports: [...c.imports, "assets/pixi-e.js"] } : c)),
    };
    const report = checkBudget(tainted, { ...exact, categories: exact.categories.map((c) => ({ ...c, limitGzipBytes: null })) });
    expect(report.errors.join("\n")).toMatch(/pixi\.js/u);
  });

  it("新增一个没有登记预算类别的分包时失败", () => {
    const manifest = loadFixture();
    const extra: BuildManifest = {
      ...manifest,
      chunks: [
        ...manifest.chunks,
        {
          fileName: "assets/Hud-z.js",
          isEntry: false,
          isDynamicEntry: true,
          facade: "src/hud/Hud.tsx",
          imports: [],
          dynamicImports: [],
          modules: ["src/hud/Hud.tsx"],
          gzipBytes: 10,
        },
      ],
    };
    const report = checkBudget(extra, exact);
    expect(report.errors).toHaveLength(1);
    expect(report.errors[0]).toContain("src/hud/Hud.tsx");
  });

  it("命令行：超预算退出码非零，刚好等于时为零", () => {
    const dir = mkdtempSync(join(tmpdir(), "shj-budget-"));
    const okCfg = join(dir, "ok.json");
    const badCfg = join(dir, "bad.json");
    writeFileSync(okCfg, JSON.stringify(exact));
    writeFileSync(badCfg, JSON.stringify(withLimit("world", 229999)));
    const run = (cfg: string) =>
      spawnSync(process.execPath, [scriptPath, "--manifest", fixturePath, "--config", cfg], { encoding: "utf8" });
    const ok = run(okCfg);
    expect(ok.status).toBe(0);
    expect(ok.stdout).toContain("src/world/WorldPage.tsx");
    const bad = run(badCfg);
    expect(bad.status).not.toBe(0);
    expect(bad.stderr).toContain("src/world/WorldPage.tsx");
  });
});
