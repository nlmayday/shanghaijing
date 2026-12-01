// 境界与功法面板的文案取用（P2 界面骨架）：和 index.ts 同一套机制，文案表单独成包，随该面板分包懒加载。
import { reportCopy } from "./index";
import { zhCNRealm, type ZhCNRealm } from "./locales/zh-CN-realm";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNRealm, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type RealmCopyKey = keyof ZhCNRealm;

export function tr<K extends RealmCopyKey>(key: K, ...args: ArgsFor<ZhCNRealm[K]>): string {
  return translator.t(key, ...args);
}
