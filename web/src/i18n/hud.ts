// 世界 HUD 的文案取用（P1-C09）：和 index.ts 同一套机制，只是文案表单独成包，随 HUD 分包懒加载。
import { reportCopy } from "./index";
import { zhCNHud, type ZhCNHud } from "./locales/zh-CN-hud";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNHud, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type HudCopyKey = keyof ZhCNHud;

export function th<K extends HudCopyKey>(key: K, ...args: ArgsFor<ZhCNHud[K]>): string {
  return translator.t(key, ...args);
}

export const lookupHudCopy = translator.lookup;
export const hasHudCopy = translator.has;
