// 世界 HUD 的文案取用（P1-C09）：和 index.ts 同一套机制，只是文案表单独成包，随 HUD 分包懒加载。
import { registerCopy, reportCopy } from "./index";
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

// HUD 分包加载时把这张表也登记进主文案表：奖励名等由世界层统一查主表（如“修为”），世界包不用直接引这张表（世界包减重，总指挥 2026-12-26）。
registerCopy(zhCNHud);
export const hasHudCopy = translator.has;
