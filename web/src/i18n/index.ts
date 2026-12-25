import { zhCN, type ZhCN } from "./locales/zh-CN";
import type { ZhCNGallery } from "./locales/zh-CN-gallery";
import type { ZhCNWorld } from "./locales/zh-CN-world";
import type { ZhCNWorldLate } from "./locales/zh-CN-world-late";
import { createTranslator, type ArgsFor, type CopyIssue, type Translator } from "./translate";

// 首屏拆分（总指挥 2026-12-25）：主文案表只放首屏要用的（白名单见 first-screen.ts）。世界、样张文案表只在这里取类型，
// 值随各自的分包加载后经 registerCopy 登记进来；登记前查这些键按缺失处理。
type AllCopy = ZhCN & ZhCNWorld & ZhCNWorldLate & ZhCNGallery;
export type CopyKey = keyof AllCopy;
export type { CopyIssue } from "./translate";

let reporter: (issue: CopyIssue) => void = (issue) => {
  console.warn(`[copy] ${issue.kind} ${issue.key} ${issue.detail}`);
};

/** 其他文案表（如随 HUD 分包的那张）共用同一个上报出口。 */
export function reportCopy(issue: CopyIssue): void {
  reporter(issue);
}

/** 正式构建里文案缺失的上报出口；P1 起接到埋点或日志通道。 */
export function setCopyReporter(next: (issue: CopyIssue) => void): void {
  reporter = next;
}

const build = (table: Readonly<Record<string, string>>): Translator<Readonly<Record<string, string>>> =>
  createTranslator(table, {
    mode: import.meta.env.DEV ? "dev" : "prod",
    report: (issue) => reporter(issue),
    locale: "zh-CN",
  });

let table: Readonly<Record<string, string>> = zhCN;
let translator = build(table);

/** 分包加载的文案表登记进来（世界、样张）；同一张表重复登记无害。 */
export function registerCopy(extra: Readonly<Record<string, string>>): void {
  table = { ...table, ...extra };
  translator = build(table);
}

export function t<K extends CopyKey>(key: K, ...args: ArgsFor<AllCopy[K]>): string {
  // 分包文案表还没登记时按动态键处理：退回键名并上报，不抛错。
  if (!translator.has(key)) return translator.lookup(key);
  return (translator.t as (key: string, ...rest: readonly unknown[]) => string)(key, ...args);
}

export const lookupCopy = (key: string, vars?: Parameters<Translator<Readonly<Record<string, string>>>["lookup"]>[1]): string => translator.lookup(key, vars);
export const hasCopy = (key: string): boolean => translator.has(key);
