// 埋点 dialogue.line.presented（06_data/03：line_key、speaker、locale、voice_state、skip）：NPC 任务对白每屏出现时报一条。
// 说话人报 NPC ID（不报显示名）；目前没有配音，voice_state 为 none；逐屏点“继续”看到的不算跳过。
import { describe, expect, it } from "vitest";
import { dialogueLineEvent } from "./npc-dialogue-telemetry";

describe("对白埋点", () => {
  it("一屏对白 → dialogue.line.presented", () => {
    expect(dialogueLineEvent({ speakerNpcId: "npc_wl_02", textKey: "loc.dialogue.sq104.a01" })).toEqual({
      name: "dialogue.line.presented",
      line_key: "loc.dialogue.sq104.a01",
      speaker: "npc_wl_02",
      locale: "zh-CN",
      voice_state: "none",
      skip: false,
    });
  });
});
