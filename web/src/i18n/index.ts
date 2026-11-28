import { zhCN, type ZhCN } from "./locales/zh-CN";
import { createTranslator, type ArgsFor, type CopyIssue } from "./translate";

export type CopyKey = keyof ZhCN;
export type { CopyIssue } from "./translate";

let reporter: (issue: CopyIssue) => void = (issue) => {
  console.warn(`[copy] ${issue.kind} ${issue.key} ${issue.detail}`);
};

/** 正式构建里文案缺失的上报出口；P1 起接到埋点或日志通道。 */
export function setCopyReporter(next: (issue: CopyIssue) => void): void {
  reporter = next;
}

const translator = createTranslator(zhCN, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: (issue) => reporter(issue),
  locale: "zh-CN",
});

export function t<K extends CopyKey>(key: K, ...args: ArgsFor<ZhCN[K]>): string {
  return translator.t(key, ...args);
}

export const lookupCopy = translator.lookup;
export const hasCopy = translator.has;
