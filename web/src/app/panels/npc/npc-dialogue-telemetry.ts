// 埋点 dialogue.line.presented（06_data/03：line_key、speaker、locale、voice_state、skip）：NPC 任务对白每屏出现时报一条。
// 说话人报 NPC ID（不报显示名）；目前没有配音，voice_state 为 none；逐屏点“继续”看到的不算跳过。
import type { UiEvent } from "../../../telemetry/ui-events";

/** 文案表的语言（各文案表同为 zh-CN，只有一种语言）。 */
const LOCALE = "zh-CN";
const NO_VOICE = "none";

export function dialogueLineEvent(line: { readonly speakerNpcId: string; readonly textKey: string }): Extract<UiEvent, { readonly name: "dialogue.line.presented" }> {
  return { name: "dialogue.line.presented", line_key: line.textKey, speaker: line.speakerNpcId, locale: LOCALE, voice_state: NO_VOICE, skip: false };
}
