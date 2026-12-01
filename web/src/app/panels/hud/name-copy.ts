// 世界画面头顶名字用的文案查询：HUD 文案包的只读入口。
// 单独成一个小模块，让世界页按需动态加载它，而不是静态引用 i18n/hud（那会把 HUD 文案包并进世界分包，拖大 HUD 分包的体积）。
import { hasHudCopy, lookupHudCopy } from "../../../i18n/hud";

export const hudNameCopy = {
  has: (key: string): boolean => hasHudCopy(key),
  lookup: (key: string): string => lookupHudCopy(key),
};
