// 回城快捷键（P2-C10，UI-HUD-007 回城部分；总指挥裁决：键位放配置，占位 H）。
// 只把按键换成意图：没在读条时按回城键＝开始；读条中再按回城键或按 Esc＝取消。是否在读条以服务端下发的回城状态为准；移动取消由移动输入发。
import config from "./combat-config.json";

export type RecallIntent = "start" | "cancel";

/** recallKeys：当前回城键（改键 UI-SET-002）；不给用配置的缺省键。 */
export function recallKeyIntent(code: string, recalling: boolean, recallKeys: readonly string[] = config.recallKeys): RecallIntent | null {
  if (recallKeys.includes(code)) return recalling ? "cancel" : "start";
  return recalling && config.cancelKeys.includes(code) ? "cancel" : null;
}
