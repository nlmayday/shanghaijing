// 角色面板的文案取用（P2 界面骨架）：和 index.ts 同一套机制，文案表单独成包，随角色分包懒加载。
import { reportCopy } from "./index";
import { zhCNCharacter, type ZhCNCharacter } from "./locales/zh-CN-character";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNCharacter, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type CharacterCopyKey = keyof ZhCNCharacter;

export function tc<K extends CharacterCopyKey>(key: K, ...args: ArgsFor<ZhCNCharacter[K]>): string {
  return translator.t(key, ...args);
}
