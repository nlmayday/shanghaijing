// 地图面板的文案取用（P2-C10）：和 index.ts 同一套机制，文案表单独成包，随地图分包懒加载。
import { hasCopy, lookupCopy, reportCopy } from "./index";
import { zhCNMap, type ZhCNMap } from "./locales/zh-CN-map";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNMap, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type MapCopyKey = keyof ZhCNMap;

export function tm<K extends MapCopyKey>(key: K, ...args: ArgsFor<ZhCNMap[K]>): string {
  return translator.t(key, ...args);
}

/** 服务端下发的地名、地点文案键：先查主表（配置内容文案在主表），再查地图表；都没有时显示键名并上报。 */
export function mapText(key: string): string {
  return hasCopy(key) ? lookupCopy(key) : translator.lookup(key);
}
