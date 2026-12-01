// 任务面板的文案取用（P2-C08）：和 index.ts 同一套机制，文案表单独成包，随任务分包懒加载。
import { hasCopy, lookupCopy, reportCopy } from "./index";
import { zhCNQuest, type ZhCNQuest } from "./locales/zh-CN-quest";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNQuest, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type QuestCopyKey = keyof ZhCNQuest;

export function tq<K extends QuestCopyKey>(key: K, ...args: ArgsFor<ZhCNQuest[K]>): string {
  return translator.t(key, ...args);
}

/**
 * 服务端下发的任务文案键（标题、目标、奖励名、对白）：先查主表（配置内容文案在主表），再查任务表；
 * 两处都没有时显示键名并经同一个上报出口上报，不显示空白。
 */
export function questText(key: string): string {
  return hasCopy(key) ? lookupCopy(key) : translator.lookup(key);
}
