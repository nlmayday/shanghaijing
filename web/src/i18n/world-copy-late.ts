// 世界后加载文案表的登记（由 world-copy.ts 动态导入，单独成包）。
import { registerCopy } from "./index";
import { zhCNWorldLate } from "./locales/zh-CN-world-late";

registerCopy(zhCNWorldLate);
