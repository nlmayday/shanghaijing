// 包体积预算检查（AGENTS.md §6）。读构建时由 budget-plugin 写出的 dist/budget-manifest.json。
// 用法：node scripts/check-budget.ts [--manifest 路径] [--config 路径]
//
// 计量单位是“一次加载要下载的脚本”：
// - 首屏 = 入口分包加上它静态导入链上的全部分包；
// - 每个懒加载入口 = 它自己加上静态导入链上的分包，减去首屏已经下载的部分，
//   再减去动态引用它的分包（及其静态导入链）里一定已经下载的部分（多个引用方取交集）。
// 每个懒加载入口必须按源码路径落进一个登记过的类别，否则失败。
import { existsSync, readFileSync, statSync } from "node:fs";
import { fileURLToPath } from "node:url";

export interface ManifestChunk {
  readonly fileName: string;
  readonly isEntry: boolean;
  readonly isDynamicEntry: boolean;
  /** 入口对应的源码（相对 web/），入口分包为 index.html，普通共享块为 null。 */
  readonly facade: string | null;
  readonly imports: readonly string[];
  readonly dynamicImports: readonly string[];
  readonly modules: readonly string[];
  readonly gzipBytes: number;
}

export interface BuildManifest {
  readonly version: 1;
  readonly chunks: readonly ManifestChunk[];
}

export interface BudgetCategory {
  readonly id: string;
  /** 源码路径前缀；入口分包用 "index.html"。 */
  readonly match: readonly string[];
  /** gzip 后字节上限；null 表示只在开发构建出现、不计预算。 */
  readonly limitGzipBytes: number | null;
  /** 上限的来历（JSON 不能写注释）。 */
  readonly note?: string;
}

export interface ExclusiveGroup {
  readonly id: string;
  /** 分包入口源码路径含其中任一片段即属于本组。 */
  readonly match: readonly string[];
  readonly note?: string;
}

export interface BudgetConfig {
  readonly categories: readonly BudgetCategory[];
  /** 首屏加载单元里不许出现的模块路径片段。 */
  readonly forbiddenInFirstScreen: readonly string[];
  /**
   * 第三方库自己懒加载的分包（如 PixiJS 的渲染器）：入口源码路径含这些片段时不单列，
   * 算进动态引用它的那个加载单元（几种渲染器都计入，偏保守）。
   */
  readonly ownedDynamic?: readonly string[];
  /**
   * 互斥的懒加载分包组（总指挥 2026-12-25）：运行时只会下载组里的一个（如 PixiJS 的 WebGL、WebGPU、Canvas 渲染器，
   * 按浏览器能力选一套）。同一加载单元里只计组内最大的那个，按最坏情况；它们共用的分包照常计入。
   */
  readonly exclusiveDynamic?: readonly ExclusiveGroup[];
  /**
   * 第三方库自己懒加载、但被我们的用法关掉、运行时不会下载的分包（总指挥 2026-12-26 世界分包减重）：
   * 如 PixiJS 以 manageImports: false 初始化时不导入的浏览器、Web Worker 环境扩展包。不算进引用它的加载单元，
   * 它静态导入的分包也不因它计入。每一组都要有测试钉住“确实关掉了”（见 note）。
   */
  readonly notLoadedDynamic?: readonly ExclusiveGroup[];
  /** 首屏 + 登录前必下分包的合计检查（DEC-2026-118③）。 */
  readonly preLogin?: PreLoginBudget;
  /** 首屏图片总量（总指挥 2026-12-02）。 */
  readonly firstScreenImages?: ImageBudget;
}

export interface PreLoginBudget {
  /** 计入合计的类别：首屏与登录前必下的懒加载分包。 */
  readonly categories: readonly string[];
  readonly limitGzipBytes: number;
  /** 这些分包里不许出现的模块路径片段。 */
  readonly forbidden: readonly string[];
  /** 上限的来历（JSON 不能写注释）。 */
  readonly note?: string;
}

export interface BudgetUnit {
  readonly name: string;
  readonly category: string;
  readonly chunks: readonly string[];
  /** 打开时实际新增下载量（预算按它判）。 */
  readonly gzipBytes: number;
  /** 懒加载入口单独加载时的大小：只减首屏、不减引用方已下载的部分。共用模块越长越大时这一列会涨（总指挥 2026-12-02）。 */
  readonly standaloneGzipBytes?: number;
  readonly limitGzipBytes: number | null;
  readonly marginBytes: number | null;
}

export interface BudgetReport {
  readonly units: readonly BudgetUnit[];
  readonly errors: readonly string[];
}

function staticClosure(
  start: string,
  byName: ReadonlyMap<string, ManifestChunk>,
  isOwned: (chunk: ManifestChunk | undefined) => boolean = () => false,
): Set<string> {
  const seen = new Set<string>();
  const stack = [start];
  while (stack.length > 0) {
    const name = stack.pop();
    if (name === undefined || seen.has(name)) continue;
    seen.add(name);
    const chunk = byName.get(name);
    for (const dep of chunk?.imports ?? []) stack.push(dep);
    for (const dyn of chunk?.dynamicImports ?? []) if (isOwned(byName.get(dyn))) stack.push(dyn);
  }
  return seen;
}

/**
 * 懒加载分包对应的源码：通常是 facade；一个分包同时是几个模块的动态入口时（例如 PixiJS 内部懒加载的模块
 * 被合进了世界分包）facade 为空，改取分包里落在某个登记类别下、路径层级最浅的本仓库源码模块（同层优先组件）。
 */
function entrySource(chunk: ManifestChunk, config: BudgetConfig): string {
  if (chunk.facade) return chunk.facade;
  const depth = (m: string): number => m.split("/").length;
  const candidates = chunk.modules
    .filter((m) => m.startsWith("src/") && categoryOf(m, config) !== undefined)
    .sort((a, b) => depth(a) - depth(b) || Number(b.endsWith(".tsx")) - Number(a.endsWith(".tsx")) || a.localeCompare(b));
  return candidates[0] ?? chunk.modules.find((m) => m.startsWith("src/")) ?? chunk.fileName;
}

function categoryOf(facade: string, config: BudgetConfig): BudgetCategory | undefined {
  return config.categories.find((c) => c.match.some((prefix) => facade === prefix || facade.startsWith(prefix)));
}

function sumGzip(names: Iterable<string>, byName: ReadonlyMap<string, ManifestChunk>): number {
  let total = 0;
  for (const n of names) total += byName.get(n)?.gzipBytes ?? 0;
  return total;
}

function makeUnit(name: string, cat: BudgetCategory, chunks: Set<string>, byName: Map<string, ManifestChunk>): BudgetUnit {
  const gzipBytes = sumGzip(chunks, byName);
  const limit = cat.limitGzipBytes;
  return {
    name,
    category: cat.id,
    chunks: [...chunks].sort(),
    gzipBytes,
    limitGzipBytes: limit,
    marginBytes: limit === null ? null : limit - gzipBytes,
  };
}

/**
 * 懒加载入口被调用时一定已经下载的分包：动态引用它的每个分包本身及其静态导入链都已加载，取所有引用方的交集（偏保守）。
 * 例如只从世界模块里打开的面板，与世界模块共用、已被合进世界分包的模块不再算进面板（P2-C10/C11 世界接线）。
 */
function loadedBefore(
  name: string,
  chunks: readonly ManifestChunk[],
  byName: ReadonlyMap<string, ManifestChunk>,
  isOwned: (chunk: ManifestChunk | undefined) => boolean,
): Set<string> {
  const closures = chunks.filter((c) => c.fileName !== name && c.dynamicImports.includes(name)).map((c) => staticClosure(c.fileName, byName, isOwned));
  const [first, ...rest] = closures;
  if (first === undefined) return new Set();
  return new Set([...first].filter((n) => rest.every((c) => c.has(n))));
}

export const PRE_LOGIN_NAME = "首屏 + 登录前必下";

/** 首屏与登录前必下分包的合计（共享块只算一次），并检查其中没有禁止的模块（DEC-2026-118③）。 */
function preLoginUnit(
  budget: PreLoginBudget,
  units: readonly BudgetUnit[],
  byName: ReadonlyMap<string, ManifestChunk>,
  errors: string[],
): BudgetUnit {
  const chunks = new Set(units.filter((u) => budget.categories.includes(u.category)).flatMap((u) => u.chunks));
  for (const name of chunks) {
    for (const mod of byName.get(name)?.modules ?? []) {
      const hit = budget.forbidden.find((f) => mod.includes(f));
      if (hit) errors.push(`登录前分包 ${name} 含有禁止的模块 ${mod}（匹配 ${hit}）`);
    }
  }
  const gzipBytes = sumGzip(chunks, byName);
  return {
    name: PRE_LOGIN_NAME,
    category: "pre-login",
    chunks: [...chunks].sort(),
    gzipBytes,
    limitGzipBytes: budget.limitGzipBytes,
    marginBytes: budget.limitGzipBytes - gzipBytes,
  };
}

/** 每个互斥组只留下最大的那个分包。 */
function dropExclusive(chunks: Set<string>, byName: ReadonlyMap<string, ManifestChunk>, groups: readonly ExclusiveGroup[]): Set<string> {
  const out = new Set(chunks);
  for (const g of groups) {
    const members = [...chunks].filter((n) => g.match.some((m) => (byName.get(n)?.facade ?? "").includes(m)));
    const keep = members.reduce<string | null>((best, n) => (best === null || (byName.get(n)?.gzipBytes ?? 0) > (byName.get(best)?.gzipBytes ?? 0) ? n : best), null);
    for (const n of members) if (n !== keep) out.delete(n);
  }
  return out;
}

export function checkBudget(manifest: BuildManifest, config: BudgetConfig): BudgetReport {
  const byName = new Map(manifest.chunks.map((c) => [c.fileName, c]));
  const owned = config.ownedDynamic ?? [];
  const isOwned = (c: ManifestChunk | undefined): boolean =>
    c !== undefined && c.isDynamicEntry && owned.some((p) => (c.facade ?? "").includes(p));
  const off = (config.notLoadedDynamic ?? []).flatMap((g) => g.match);
  // 计入引用方的第三方懒加载分包：去掉被关掉、不会下载的那些。
  const isFollowed = (c: ManifestChunk | undefined): boolean => isOwned(c) && !off.some((m) => (c?.facade ?? "").includes(m));
  const errors: string[] = [];
  const units: BudgetUnit[] = [];

  const entries = manifest.chunks.filter((c) => c.isEntry);
  if (entries.length !== 1) errors.push(`应当恰好有一个首屏入口分包，实际 ${entries.length} 个`);
  const firstScreen = new Set<string>();
  for (const entry of entries) {
    const facade = entry.facade ?? entry.fileName;
    const cat = categoryOf(facade, config);
    const closure = staticClosure(entry.fileName, byName);
    closure.forEach((n) => firstScreen.add(n));
    if (!cat) {
      errors.push(`入口 ${facade}（${entry.fileName}）没有登记预算类别`);
      continue;
    }
    units.push(makeUnit(facade, cat, closure, byName));
    for (const name of closure) {
      for (const mod of byName.get(name)?.modules ?? []) {
        const hit = config.forbiddenInFirstScreen.find((f) => mod.includes(f));
        if (hit) errors.push(`首屏分包 ${name} 含有禁止的模块 ${mod}（匹配 ${hit}）`);
      }
    }
  }

  for (const chunk of manifest.chunks.filter((c) => c.isDynamicEntry && !isOwned(c))) {
    const facade = entrySource(chunk, config);
    const cat = categoryOf(facade, config);
    if (!cat) {
      errors.push(`懒加载分包 ${facade}（${chunk.fileName}）没有登记预算类别`);
      continue;
    }
    const loaded = loadedBefore(chunk.fileName, manifest.chunks, byName, isFollowed);
    const closure = [...staticClosure(chunk.fileName, byName, isFollowed)];
    const own = dropExclusive(new Set(closure.filter((n) => n === chunk.fileName || (!firstScreen.has(n) && !loaded.has(n)))), byName, config.exclusiveDynamic ?? []);
    const standalone = closure.filter((n) => n === chunk.fileName || !firstScreen.has(n));
    units.push({ ...makeUnit(facade, cat, own, byName), standaloneGzipBytes: sumGzip(standalone, byName) });
  }

  if (config.preLogin) units.push(preLoginUnit(config.preLogin, units, byName, errors));

  for (const u of units) {
    if (u.marginBytes !== null && u.marginBytes < 0) {
      errors.push(
        `${u.category} 分包 ${u.name}（${u.chunks.join(", ")}）gzip 后 ${u.gzipBytes} 字节，超出预算 ${-u.marginBytes} 字节`,
      );
    }
  }
  return { units, errors };
}

export function formatReport(report: BudgetReport): string {
  const kb = (n: number): string => (n / 1024).toFixed(1);
  const lines = report.units.map((u) => {
    const limit = u.limitGzipBytes === null ? "不计预算" : `上限 ${kb(u.limitGzipBytes)} KB，余量 ${kb(u.marginBytes ?? 0)} KB`;
    const alone = u.standaloneGzipBytes === undefined ? "" : `（新增下载；单独 ${kb(u.standaloneGzipBytes)} KB）`;
    return `${u.category.padEnd(12)} ${kb(u.gzipBytes).padStart(7)} KB${alone}  ${limit}  ${u.name}`;
  });
  return ["包体积（gzip 后）：", ...lines].join("\n");
}

export interface ImageBudget {
  /** 首屏允许出现的图片资源 ID（登录背景、标志）。 */
  readonly ids: readonly string[];
  readonly limitBytes: number;
  /** false：只报告不判失败（素材管线转 WebP 之前）。 */
  readonly enforce: boolean;
  readonly note?: string;
}

export interface ImageReport {
  readonly totalBytes: number;
  readonly limitBytes: number;
  readonly enforce: boolean;
  readonly overLimit: boolean;
  readonly errors: readonly string[];
}

/** 首屏图片总量：按资源清单找到名单里每张图的文件，累加字节。名单 ID 找不到总是失败；超上限只在 enforce 时失败。 */
export function checkFirstScreenImages(
  entries: readonly { readonly id: string; readonly file: string }[],
  sizeOf: (file: string) => number,
  budget: ImageBudget,
): ImageReport {
  const byId = new Map(entries.map((e) => [e.id, e.file]));
  const errors: string[] = [];
  let totalBytes = 0;
  for (const id of budget.ids) {
    const file = byId.get(id);
    if (file === undefined) errors.push(`首屏图片名单里的 ${id} 在资源清单里找不到`);
    else totalBytes += sizeOf(file);
  }
  const overLimit = totalBytes > budget.limitBytes;
  if (overLimit && budget.enforce) errors.push(`首屏图片总量 ${totalBytes} 字节，超过上限 ${budget.limitBytes} 字节`);
  return { totalBytes, limitBytes: budget.limitBytes, enforce: budget.enforce, overLimit, errors };
}

export function formatImageReport(r: ImageReport): string {
  const kb = (n: number): string => (n / 1024).toFixed(1);
  const verdict = r.overLimit ? "超出" : "未超";
  const mode = r.enforce ? "超出判失败" : "只报告，不判失败";
  return `首屏图片总量 ${kb(r.totalBytes)} KB  上限 ${kb(r.limitBytes)} KB（${verdict}；${mode}）`;
}

function argValue(flag: string, fallback: string): string {
  const i = process.argv.indexOf(flag);
  const v = i >= 0 ? process.argv[i + 1] : undefined;
  return v ?? fallback;
}

/** 读素材包清单（make assets 生成，不进 git）；还没生成时跳过并说明。 */
function reportImages(root: URL, budget: ImageBudget): readonly string[] {
  const packs = new URL("public/packs/", root);
  const manifestFile = new URL("manifest.json", packs);
  if (!existsSync(manifestFile)) {
    console.log("首屏图片总量：素材包未生成（make assets），跳过");
    return [];
  }
  const parsed = JSON.parse(readFileSync(manifestFile, "utf8")) as { entries?: { id: string; file: string }[] };
  const r = checkFirstScreenImages(parsed.entries ?? [], (file) => statSync(new URL(file, packs)).size, budget);
  console.log(formatImageReport(r));
  return r.errors;
}

function main(): void {
  const root = new URL("..", import.meta.url);
  const manifestPath = argValue("--manifest", fileURLToPath(new URL("dist/budget-manifest.json", root)));
  const configPath = argValue("--config", fileURLToPath(new URL("budget.config.json", root)));
  const manifest = JSON.parse(readFileSync(manifestPath, "utf8")) as BuildManifest;
  const config = JSON.parse(readFileSync(configPath, "utf8")) as BudgetConfig;
  const report = checkBudget(manifest, config);
  console.log(formatReport(report));
  const imageErrors = config.firstScreenImages ? reportImages(root, config.firstScreenImages) : [];
  const errors = [...report.errors, ...imageErrors];
  for (const e of errors) console.error(`包体积预算未通过：${e}`);
  if (errors.length > 0) process.exit(1);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) main();
