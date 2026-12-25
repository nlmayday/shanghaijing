// 世界分包入口导入它：把进游戏以后马上要用的文案表登记进 t()（首屏拆分，总指挥 2026-12-25）。
// 长文案（游戏内错误码、技能说明等）在后加载表里，lateCopyReady() 异步加载；世界会话开始前要等它（WorldPage）。
import { registerCopy } from "./index";
import { zhCNWorld } from "./locales/zh-CN-world";

registerCopy(zhCNWorld);

let late: Promise<void> | null = null;

/** 加载并登记后加载文案表；重复调用返回同一个 Promise。加载失败时下次调用重试。 */
export function lateCopyReady(): Promise<void> {
  late ??= import("./world-copy-late").then(
    () => undefined,
    (error: unknown) => {
      late = null;
      throw error;
    },
  );
  return late;
}
