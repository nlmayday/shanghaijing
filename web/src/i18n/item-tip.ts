// 物品提示的文案取用（P2-C02 接线）：和 index.ts 同一套机制，文案表单独成包，随背包、角色、仓库、商店等面板分包加载。
import { reportCopy } from "./index";
import { zhCNItemTip, type ZhCNItemTip } from "./locales/zh-CN-item-tip";
import { createTranslator, type ArgsFor } from "./translate";

// 标成无副作用：经 ui 的导出入口被首屏间接引用时，没用到就整张表摇掉，不进首屏。
const translator = /* @__PURE__ */ createTranslator(zhCNItemTip, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type ItemTipCopyKey = keyof ZhCNItemTip;

export function ti<K extends ItemTipCopyKey>(key: K, ...args: ArgsFor<ZhCNItemTip[K]>): string {
  return translator.t(key, ...args);
}

/** 由服务端 ID 拼出的键：表里有就给文案，没有给 null（调用方决定兜底）。 */
export function tiOptional(key: string): string | null {
  return translator.has(key) ? translator.lookup(key) : null;
}
