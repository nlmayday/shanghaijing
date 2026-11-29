import { useEffect, useRef } from "react";
import type { UiTelemetry } from "../../../telemetry/ui-events";
import type { HudView } from "./hud-types";

export const HUD_SCREEN_ID = "UI-HUD-001";
export const TARGET_SCREEN_ID = "UI-HUD-002";

// 埋点接到内存缓冲（同 C03）：进入世界发一次 UI-HUD-001；首次读到数据后发 loaded；每选中一个新目标发一次 UI-HUD-002。
export function useHudTelemetry(telemetry: UiTelemetry, now: () => number, view: HudView): void {
  const loaded = useRef(false);
  const lastTarget = useRef<string | null>(null);
  const targetId = view.target?.id ?? null;

  useEffect(() => {
    telemetry.emit({ name: "ui.screen.opened", screen_id: HUD_SCREEN_ID, entry: "world", navigation_id: `nav-${now()}` });
    // 只在挂载时发一次。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (loaded.current || view.phase === "loading") return;
    loaded.current = true;
    telemetry.emit({ name: "ui.screen.loaded", screen_id: HUD_SCREEN_ID, load_ms: 0, state: view.phase === "error" ? "error" : "ready", cache: "none" });
  }, [telemetry, view.phase]);

  useEffect(() => {
    if (targetId !== null && lastTarget.current !== targetId) {
      telemetry.emit({ name: "ui.screen.opened", screen_id: TARGET_SCREEN_ID, entry: "select", navigation_id: `nav-${now()}` });
      telemetry.emit({ name: "ui.screen.loaded", screen_id: TARGET_SCREEN_ID, load_ms: 0, state: "ready", cache: "none" });
    }
    lastTarget.current = targetId;
    // now 与 telemetry 在 HUD 生命周期内不变。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [targetId]);
}
