// 设置窗口的文案取用（P2-C11）：和 index.ts 同一套机制，文案表单独成包，随设置分包懒加载。
import { reportCopy } from "./index";
import { zhCNSettings, type ZhCNSettings } from "./locales/zh-CN-settings";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNSettings, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type SettingsCopyKey = keyof ZhCNSettings;

export function tset<K extends SettingsCopyKey>(key: K, ...args: ArgsFor<ZhCNSettings[K]>): string {
  return translator.t(key, ...args);
}

/** 拼出来的键（设置项名、选项名、提示）：表里没有时返回 null，不上报。 */
export function tsetMaybe(key: string): string | null {
  return key in zhCNSettings ? translator.lookup(key) : null;
}
