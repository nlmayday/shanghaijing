// 预警实际渲染后的上报（P1-C11，06_data/03 §4 combat.telegraph.visible）。
import type { UiEvent } from "../telemetry/ui-events";
import { fpsBand } from "./scene/telegraph-style";
import type { TelegraphEnd } from "./scene/telegraph-tracker";

export function telegraphVisibleEvent(end: TelegraphEnd, fps: number): UiEvent {
  return {
    name: "combat.telegraph.visible",
    skill_id: end.skillId,
    root_event_id: end.rootEventId.toString(),
    visible_ms: Math.round(end.visibleMs),
    occlusion_ratio: null,
    fps_band: fpsBand(fps),
  };
}
