// 商店面板的文案取用（P2 界面骨架）：和 index.ts 同一套机制，文案表单独成包，随商店分包懒加载。
import { reportCopy } from "./index";
import { zhCNShop, type ZhCNShop } from "./locales/zh-CN-shop";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNShop, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type ShopCopyKey = keyof ZhCNShop;

export function tsp<K extends ShopCopyKey>(key: K, ...args: ArgsFor<ZhCNShop[K]>): string {
  return translator.t(key, ...args);
}
