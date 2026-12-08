// NPC 服务菜单面板的文案取用（P2-C14）：和 index.ts 同一套机制，文案表单独成包，随 NPC 菜单分包懒加载。
import { reportCopy } from "./index";
import { zhCNNpcMenu, type ZhCNNpcMenu } from "./locales/zh-CN-npc-menu";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNNpcMenu, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type NpcMenuCopyKey = keyof ZhCNNpcMenu;

export function tn<K extends NpcMenuCopyKey>(key: K, ...args: ArgsFor<ZhCNNpcMenu[K]>): string {
  return translator.t(key, ...args);
}
