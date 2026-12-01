// 背包面板的文案取用（P2 界面骨架）：和 index.ts 同一套机制，文案表单独成包，随背包分包懒加载。
import { reportCopy } from "./index";
import { zhCNBag, type ZhCNBag } from "./locales/zh-CN-bag";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNBag, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type BagCopyKey = keyof ZhCNBag;

export function tb<K extends BagCopyKey>(key: K, ...args: ArgsFor<ZhCNBag[K]>): string {
  return translator.t(key, ...args);
}
