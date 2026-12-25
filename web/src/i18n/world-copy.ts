// 世界分包入口导入它：把进游戏以后用的文案表登记进 t()（首屏拆分，总指挥 2026-12-25）。
import { registerCopy } from "./index";
import { zhCNWorld } from "./locales/zh-CN-world";

registerCopy(zhCNWorld);
