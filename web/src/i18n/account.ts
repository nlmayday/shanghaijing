// 登录页区服、公告与随机名的文案取用：和 index.ts 同一套机制，文案表单独成包。
import { reportCopy } from "./index";
import { zhCNAccount, type ZhCNAccount } from "./locales/zh-CN-account";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNAccount, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type AccountCopyKey = keyof ZhCNAccount;

export function ta<K extends AccountCopyKey>(key: K, ...args: ArgsFor<ZhCNAccount[K]>): string {
  return translator.t(key, ...args);
}

/** 服务端下发的文案键（区服名、配置公告，P2-B18）：查得到才显示，查不到由调用方回退，不显示键名。 */
export const accountCopy = {
  has: (key: string): boolean => translator.has(key),
  lookup: (key: string): string => translator.lookup(key),
};
