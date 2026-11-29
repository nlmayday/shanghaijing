import { describe, expect, it } from "vitest";
import { telegraphVisibleEvent } from "./telegraph-report";

describe("combat.telegraph.visible", () => {
  it("带技能、根事件 ID（十进制字符串）、可见时长与帧率档；遮挡比例暂报 null", () => {
    const e = telegraphVisibleEvent({ rootEventId: 123456789012345678n, skillId: "boss_slam", visibleMs: 1840 }, 58);
    expect(e).toEqual({
      name: "combat.telegraph.visible",
      skill_id: "boss_slam",
      root_event_id: "123456789012345678",
      visible_ms: 1840,
      occlusion_ratio: null,
      fps_band: "high",
    });
  });

  it("可见时长取整数毫秒", () => {
    const e = telegraphVisibleEvent({ rootEventId: 1n, skillId: "s", visibleMs: 100.6 }, 20);
    expect(e).toMatchObject({ visible_ms: 101, fps_band: "low" });
  });
});
