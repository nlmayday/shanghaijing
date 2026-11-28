import { zhCN } from "./locales/zh-CN";

export type CopyKey = keyof typeof zhCN;

export function t(key: CopyKey): string {
  return zhCN[key];
}
