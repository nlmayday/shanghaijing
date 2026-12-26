import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { checkBudget, checkFirstScreenImages, formatImageReport, formatReport, type BudgetConfig, type BuildManifest } from "./check-budget.ts";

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

  it("PixiJS 自己懒加载的渲染器分包算进引用它的世界模块，不单列", () => {
    const manifest = loadFixture();
    const renderer = {
      fileName: "assets/WebGLRenderer-r.js",
      isEntry: false,
      isDynamicEntry: true,
      facade: "../node_modules/.pnpm/pixi.js@8.23.0/node_modules/pixi.js/lib/rendering/renderers/gl/WebGLRenderer.mjs",
      imports: ["assets/pixi-e.js"],
      dynamicImports: [],
      modules: ["../node_modules/.pnpm/pixi.js@8.23.0/node_modules/pixi.js/lib/rendering/renderers/gl/WebGLRenderer.mjs"],
      gzipBytes: 5000,
    };
    const chunks = manifest.chunks.map((c) =>
      c.fileName === "assets/pixi-e.js" ? { ...c, dynamicImports: [renderer.fileName] } : c,
    );
    const withRenderer: BuildManifest = { ...manifest, chunks: [...chunks, renderer] };
    const owned: BudgetConfig = { ...exact, ownedDynamic: ["/pixi.js@"] };
    const report = checkBudget(withRenderer, owned);
    expect(report.units.find((u) => u.category === "world")?.gzipBytes).toBe(235000);
    expect(report.errors).toEqual(["world 分包 src/world/WorldPage.tsx（assets/WebGLRenderer-r.js, assets/WorldPage-b.js, assets/pixi-e.js）gzip 后 235000 字节，超出预算 5000 字节"]);
    expect(report.units.some((u) => u.name.includes("WebGLRenderer"))).toBe(false);
    expect(checkBudget(withRenderer, exact).errors.join("\n")).toContain("没有登记预算类别");
  });

  it("互斥的渲染器分包（运行时只下载一套）：同一加载单元里只算最大的那套，按最坏情况；没登记互斥组时几套都算", () => {
    const manifest = loadFixture();
    const pixi = "../node_modules/.pnpm/pixi.js@8.23.0/node_modules/pixi.js/lib/rendering/renderers/";
    const mk = (name: string, path: string, gzipBytes: number) => ({
      fileName: `assets/${name}.js`, isEntry: false, isDynamicEntry: true, facade: `${pixi}${path}`,
      imports: ["assets/pixi-e.js"], dynamicImports: [], modules: [`${pixi}${path}`], gzipBytes,
    });
    const gl = mk("WebGLRenderer-r", "gl/WebGLRenderer.mjs", 5000);
    const gpu = mk("WebGPURenderer-r", "gpu/WebGPURenderer.mjs", 4000);
    const chunks = manifest.chunks.map((c) => (c.fileName === "assets/pixi-e.js" ? { ...c, dynamicImports: [gl.fileName, gpu.fileName] } : c));
    const built: BuildManifest = { ...manifest, chunks: [...chunks, gl, gpu] };
    const owned: BudgetConfig = { ...exact, ownedDynamic: ["/pixi.js@"] };
    const world = (cfg: BudgetConfig) => checkBudget(built, cfg).units.find((u) => u.category === "world");
    expect(world(owned)?.gzipBytes).toBe(239000);
    const exclusive: BudgetConfig = { ...owned, exclusiveDynamic: [{ id: "pixi-renderer", match: ["/gl/WebGLRenderer", "/gpu/WebGPURenderer", "/canvas/CanvasRenderer"] }] };
    expect(world(exclusive)?.gzipBytes).toBe(235000);
    expect(world(exclusive)?.chunks).not.toContain(gpu.fileName);
  });

  it("第三方库的懒加载分包被我们关掉（notLoadedDynamic，如 PixiJS 的环境扩展在 manageImports: false 时不下载）：不算进引用方；它静态导入的分包也不再因它计入", () => {
    const manifest = loadFixture();
    const env = "../node_modules/.pnpm/pixi.js@8.23.0/node_modules/pixi.js/lib/environment-";
    const shared = { fileName: "assets/envShared-s.js", isEntry: false, isDynamicEntry: false, facade: null, imports: [], dynamicImports: [], modules: [`${env}webworker/x.mjs`], gzipBytes: 3000 };
    const mk = (name: string, path: string, gzipBytes: number) => ({
      fileName: `assets/${name}.js`, isEntry: false, isDynamicEntry: true, facade: `${env}${path}`,
      imports: ["assets/pixi-e.js", shared.fileName], dynamicImports: [], modules: [`${env}${path}`], gzipBytes,
    });
    const browser = mk("browserAll-b", "browser/browserAll.mjs", 6000);
    const worker = mk("webworkerAll-w", "webworker/webworkerAll.mjs", 2000);
    const chunks = manifest.chunks.map((c) => (c.fileName === "assets/pixi-e.js" ? { ...c, dynamicImports: [browser.fileName, worker.fileName] } : c));
    const built: BuildManifest = { ...manifest, chunks: [...chunks, shared, browser, worker] };
    const owned: BudgetConfig = { ...exact, ownedDynamic: ["/pixi.js@"] };
    const world = (cfg: BudgetConfig) => checkBudget(built, cfg).units.find((u) => u.category === "world");
    expect(world(owned)?.gzipBytes).toBe(230000 + 6000 + 2000 + 3000);
    const off: BudgetConfig = { ...owned, notLoadedDynamic: [{ id: "pixi-environment", match: ["/environment-browser/browserAll", "/environment-webworker/webworkerAll"] }] };
    expect(world(off)?.gzipBytes).toBe(230000);
    expect(world(off)?.chunks).not.toContain(browser.fileName);
    expect(checkBudget(built, off).errors).toEqual([]);
    // 打包器把要用的模块放进了这个分包、被计入的分包静态导入它时，它照样会下载，照样计入。
    const statically: BuildManifest = { ...built, chunks: built.chunks.map((c) => (c.fileName === "assets/pixi-e.js" ? { ...c, imports: [...c.imports, worker.fileName] } : c)) };
    const w = checkBudget(statically, off).units.find((u) => u.category === "world");
    expect(w?.chunks).toContain(worker.fileName);
    expect(w?.gzipBytes).toBe(230000 + 2000 + 3000);
  });

  it("只从世界模块里懒加载的面板：世界模块已经下载，它的静态导入链不再算进面板（P2-C10/C11 世界接线）", () => {
    const manifest = loadFixture();
    const panel = {
      fileName: "assets/GameMap-g.js",
      isEntry: false,
      isDynamicEntry: true,
      facade: "src/app/panels/map/GameMapWindow.tsx",
      imports: ["assets/WorldPage-b.js", "assets/map-only-h.js"],
      dynamicImports: [],
      modules: ["src/app/panels/map/GameMapWindow.tsx"],
      gzipBytes: 6000,
    };
    const mapOnly = { fileName: "assets/map-only-h.js", isEntry: false, isDynamicEntry: false, facade: null, imports: [], dynamicImports: [], modules: ["src/app/panels/map/map-model.ts"], gzipBytes: 3000 };
    const chunks = manifest.chunks.map((c) => (c.fileName === "assets/WorldPage-b.js" ? { ...c, dynamicImports: [panel.fileName] } : c));
    const report = checkBudget({ ...manifest, chunks: [...chunks, panel, mapOnly] }, exact);
    const unit = report.units.find((u) => u.name === "src/app/panels/map/GameMapWindow.tsx");
    expect(unit?.chunks).toEqual(["assets/GameMap-g.js", "assets/map-only-h.js"]);
    expect(unit?.gzipBytes).toBe(9000);
    expect(report.errors).toEqual([]);
    // 总指挥 2026-12-02：另打一列“单独加载时的大小”（只减首屏），共用模块越长越大能看出来；预算仍按“打开时实际新增下载量”判。
    // 单独加载要连世界模块及其静态导入链一起下载，所以比新增下载量大得多。
    const worldPage = manifest.chunks.find((c) => c.fileName === "assets/WorldPage-b.js");
    expect(unit?.standaloneGzipBytes ?? 0).toBeGreaterThanOrEqual(9000 + (worldPage?.gzipBytes ?? 0));
    const line = formatReport(report).split("\n").find((l) => l.includes("GameMapWindow"));
    expect(line).toContain("新增下载");
    expect(line).toContain("单独");
  });

  it("面板同时被首屏和世界模块懒加载时，只减去两者都已下载的部分（取交集，偏保守）", () => {
    const manifest = loadFixture();
    const chunks = manifest.chunks.map((c) =>
      c.fileName === "assets/WorldPage-b.js"
        ? { ...c, dynamicImports: ["assets/DemoPanel-d.js"] }
        : c.fileName === "assets/DemoPanel-d.js"
          ? { ...c, imports: ["assets/shared-c.js", "assets/pixi-e.js"] }
          : c,
    );
    const report = checkBudget({ ...manifest, chunks }, exact);
    expect(report.units.find((u) => u.name === "src/app/panels/demo/DemoPanel.tsx")?.gzipBytes).toBe(210000);
  });

  it("分包同时是几个模块的动态入口（facade 为空）时按其中的本仓库源码归类", () => {
    const manifest = loadFixture();
    const merged: BuildManifest = {
      ...manifest,
      chunks: manifest.chunks.map((c) =>
        c.fileName === "assets/WorldPage-b.js"
          ? { ...c, facade: null, modules: ["../node_modules/x/a.js", "src/assets/loader.ts", "src/world/data/map.json", "src/world/WorldPage.tsx"] }
          : c,
      ),
    };
    const report = checkBudget(merged, exact);
    expect(report.errors).toEqual([]);
    expect(report.units.find((u) => u.category === "world")?.name).toBe("src/world/WorldPage.tsx");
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

// DEC-2026-118③：首屏 + 登录前必下分包（session 类别）合计上限，且都不含 protobuf 运行时与生成代码。
describe("登录前下载合计", () => {
  const servicesChunk = {
    fileName: "assets/services-s.js",
    isEntry: false,
    isDynamicEntry: true,
    facade: "src/app/account/services.ts",
    imports: ["assets/shared-c.js"],
    dynamicImports: [],
    modules: ["src/app/account/services.ts", "src/protocol/json-codec.ts"],
    gzipBytes: 5000,
  };
  const withServices = (extraModules: readonly string[] = []): BuildManifest => {
    const manifest = loadFixture();
    return { ...manifest, chunks: [...manifest.chunks, { ...servicesChunk, modules: [...servicesChunk.modules, ...extraModules] }] };
  };
  const preLoginConfig = (limit: number): BudgetConfig => ({
    ...exact,
    categories: [...exact.categories, { id: "session", match: ["src/app/account/services.ts"], limitGzipBytes: 5000 }],
    preLogin: { categories: ["first-screen", "session"], limitGzipBytes: limit, forbidden: ["/@bufbuild/protobuf/", "src/gen/"] },
  });
  const runtime = "node_modules/.pnpm/@bufbuild+protobuf@2.17.0/node_modules/@bufbuild/protobuf/dist/esm/from-json.js";

  it("合计 = 首屏 + session 分包（共享块只算一次），刚好等于上限时通过", () => {
    const report = checkBudget(withServices(), preLoginConfig(107000));
    expect(report.errors).toEqual([]);
    const unit = report.units.find((u) => u.category === "pre-login");
    expect(unit?.gzipBytes).toBe(107000);
    expect(unit?.marginBytes).toBe(0);
    expect(unit?.chunks).toEqual(["assets/index-a.js", "assets/services-s.js", "assets/shared-c.js"]);
  });

  it("超出 1 字节时失败并写明是登录前合计", () => {
    const report = checkBudget(withServices(), preLoginConfig(106999));
    expect(report.errors).toHaveLength(1);
    expect(report.errors[0]).toContain("首屏 + 登录前必下");
  });

  it("登录前分包含 protobuf 运行时或生成代码时失败", () => {
    const report = checkBudget(withServices([runtime, "src/gen/shj/v1/common_pb.ts"]), preLoginConfig(107000));
    expect(report.errors.join("\n")).toContain(runtime);
    expect(report.errors.join("\n")).toContain("src/gen/shj/v1/common_pb.ts");
  });

  it("世界分包里的 protobuf 运行时不算登录前", () => {
    const manifest = withServices();
    const tainted: BuildManifest = {
      ...manifest,
      chunks: manifest.chunks.map((c) => (c.fileName === "assets/WorldPage-b.js" ? { ...c, modules: [...c.modules, runtime] } : c)),
    };
    expect(checkBudget(tainted, preLoginConfig(107000)).errors).toEqual([]);
  });

  it("仓库预算：登录前合计上限 80 KB，禁止 protobuf 运行时与生成代码", () => {
    const real = JSON.parse(readFileSync(fileURLToPath(new URL("../budget.config.json", import.meta.url)), "utf8")) as BudgetConfig;
    expect(real.preLogin?.limitGzipBytes).toBe(80 * 1024);
    expect(real.preLogin?.categories).toEqual(["first-screen", "session"]);
    expect(real.preLogin?.forbidden).toEqual(expect.arrayContaining(["/@bufbuild/protobuf/", "src/gen/"]));
  });

  it("仓库预算：门派表现分包单独一类，上限 60 KB，排在世界类之前（先匹配先得）", () => {
    const real = JSON.parse(readFileSync(fileURLToPath(new URL("../budget.config.json", import.meta.url)), "utf8")) as BudgetConfig;
    const ids = real.categories.map((c) => c.id);
    const fx = real.categories.find((c) => c.id === "fx-content");
    expect(fx?.match).toEqual(["src/world/fx/content/"]);
    expect(fx?.limitGzipBytes).toBe(60 * 1024);
    expect(ids.indexOf("fx-content")).toBeGreaterThanOrEqual(0);
    expect(ids.indexOf("fx-content")).toBeLessThan(ids.indexOf("world"));
  });
});

// 首屏图片总量（总指挥 2026-12-02，用户：能用 CSS 就不用图）：首屏只许登录背景与标志，合计目标 ≤400 KB；
// 素材管线转 WebP 之前只报告不判失败（enforce=false），转完后改成判失败。
describe("首屏图片总量", () => {
  const entries = [
    { id: "BG", file: "illusts/BG.webp" },
    { id: "LOGO", file: "decors/LOGO.webp" },
    { id: "OTHER", file: "icons/OTHER.webp" },
  ];
  const sizes: Record<string, number> = { "illusts/BG.webp": 300_000, "decors/LOGO.webp": 60_000, "icons/OTHER.webp": 999_999 };
  const sizeOf = (file: string): number => sizes[file] ?? 0;

  it("只累加名单里的图片", () => {
    const r = checkFirstScreenImages(entries, sizeOf, { ids: ["BG", "LOGO"], limitBytes: 409_600, enforce: true });
    expect(r.totalBytes).toBe(360_000);
    expect(r.errors).toEqual([]);
    expect(r.overLimit).toBe(false);
  });

  it("超出上限：enforce 为 false 时只报告，不算失败；为 true 时失败", () => {
    const soft = checkFirstScreenImages(entries, sizeOf, { ids: ["BG", "LOGO"], limitBytes: 100_000, enforce: false });
    expect(soft.overLimit).toBe(true);
    expect(soft.errors).toEqual([]);
    const hard = checkFirstScreenImages(entries, sizeOf, { ids: ["BG", "LOGO"], limitBytes: 100_000, enforce: true });
    expect(hard.errors).toHaveLength(1);
  });

  it("名单里的 ID 在资源清单里找不到：总是失败（配置写错）", () => {
    const r = checkFirstScreenImages(entries, sizeOf, { ids: ["BG", "NOPE"], limitBytes: 409_600, enforce: false });
    expect(r.errors.join("")).toContain("NOPE");
  });

  it("报告里有一行“首屏图片总量”，写明合计、上限与是否判失败", () => {
    const r = checkFirstScreenImages(entries, sizeOf, { ids: ["BG", "LOGO"], limitBytes: 100_000, enforce: false });
    const line = formatImageReport(r);
    expect(line).toContain("首屏图片总量");
    expect(line).toContain("351.6 KB");
    expect(line).toContain("97.7 KB");
    expect(line).toContain("只报告");
  });
});

// 总指挥 2026-12-02：素材管线已转 WebP（005ee654），首屏图片总量改为判失败；名单只有登录主视觉（标志到了再加）。
describe("首屏图片总量的正式配置", () => {
  it("判失败、上限 400 KB、名单只含登录页的图（主视觉加标志）", () => {
    const config = JSON.parse(readFileSync(fileURLToPath(new URL("../budget.config.json", import.meta.url)), "utf8")) as BudgetConfig;
    expect(config.firstScreenImages?.enforce).toBe(true);
    expect(config.firstScreenImages?.limitBytes).toBe(409_600);
    expect(config.firstScreenImages?.ids).toEqual(["UI_LOGIN_KEYART_ILLUST_V001", "UI_LOGO_DEFAULT_EMBLEM_V002"]);
  });
});
