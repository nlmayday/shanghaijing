// 删除角色与恢复的文案取用（P2-C11）：和 index.ts 同一套机制，文案表单独成包，随选角分包加载（不进首屏）。
import { reportCopy } from "./index";
import { zhCNRoleDelete, type ZhCNRoleDelete } from "./locales/zh-CN-role-delete";
import { createTranslator, type ArgsFor } from "./translate";

const translator = createTranslator(zhCNRoleDelete, {
  mode: import.meta.env.DEV ? "dev" : "prod",
  report: reportCopy,
  locale: "zh-CN",
});

export type RoleDeleteCopyKey = keyof ZhCNRoleDelete;

export function trd<K extends RoleDeleteCopyKey>(key: K, ...args: ArgsFor<ZhCNRoleDelete[K]>): string {
  return translator.t(key, ...args);
}
