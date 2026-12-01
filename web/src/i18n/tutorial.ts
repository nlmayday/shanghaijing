// 新手引导的文案取用（P2-C09）：和 index.ts 同一套机制，文案表单独成包，随引导分包懒加载。
import { hasCopy, lookupCopy, reportCopy } from "./index";
import { zhCNTutorial, type ZhCNTutorial } from "./locales/zh-CN-tutorial";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNTutorial, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type TutorialCopyKey = keyof ZhCNTutorial;

export function tt<K extends TutorialCopyKey>(key: K, ...args: ArgsFor<ZhCNTutorial[K]>): string {
  return translator.t(key, ...args);
}

/** 服务端下发的教学文案键（教学名、提示、物品名）：先查主表，再查引导表；都没有时显示键名并上报。 */
export function tutorialText(key: string): string {
  return hasCopy(key) ? lookupCopy(key) : translator.lookup(key);
}
