// 仓库面板的文案取用（P2 界面骨架）：和 index.ts 同一套机制，文案表单独成包，随仓库分包懒加载。
import { reportCopy } from "./index";
import { zhCNWarehouse, type ZhCNWarehouse } from "./locales/zh-CN-warehouse";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNWarehouse, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type WarehouseCopyKey = keyof ZhCNWarehouse;

export function tw<K extends WarehouseCopyKey>(key: K, ...args: ArgsFor<ZhCNWarehouse[K]>): string {
  return translator.t(key, ...args);
}
