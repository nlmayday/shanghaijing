// 拾取列表与地面掉落标签的文案取用（P2-C13）：和 index.ts 同一套机制，文案表单独成包。
import { reportCopy } from "./index";
import { zhCNLoot, type ZhCNLoot } from "./locales/zh-CN-loot";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNLoot, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type LootCopyKey = keyof ZhCNLoot;

export function tl<K extends LootCopyKey>(key: K, ...args: ArgsFor<ZhCNLoot[K]>): string {
  return translator.t(key, ...args);
}
