import { useEffect, useRef } from "react";
import type { UiTelemetry } from "../../../telemetry/ui-events";
import type { HudView } from "./hud-types";

export const HUD_SCREEN_ID = "UI-HUD-001";
export const TARGET_SCREEN_ID = "UI-HUD-002";
export const DEATH_SCREEN_ID = "UI-HUD-006";
export const NET_SCREEN_ID = "UI-HUD-009";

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

  // 死亡界面（UI-HUD-006）、网络横幅（UI-HUD-009）每次出现发一次打开与加载事件。
  const dead = view.death !== null;
  const bannerShown = view.link.lost === null && (view.net === "reconnecting" || view.net === "down");
  const wasDead = useRef(false);
  const wasBanner = useRef(false);
  useEffect(() => {
    if (dead && !wasDead.current) emitScreen(telemetry, now, DEATH_SCREEN_ID, "death");
    wasDead.current = dead;
    // now 与 telemetry 在 HUD 生命周期内不变。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dead]);
  useEffect(() => {
    if (bannerShown && !wasBanner.current) emitScreen(telemetry, now, NET_SCREEN_ID, "network");
    wasBanner.current = bannerShown;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bannerShown]);

  // 网络档位变化：client.network.changed。丢包率客户端测不到，上报 null。
  const lastNet = useRef(view.net);
  useEffect(() => {
    if (lastNet.current !== view.net) {
      telemetry.emit({ name: "client.network.changed", from: lastNet.current, to: view.net, rtt_ms: view.link.rttMs, loss: null, reconnect: view.link.attempt });
      lastNet.current = view.net;
    }
    // 只在档位变化时发；rtt 与次数取变化那一刻的值。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [view.net]);
}

function emitScreen(telemetry: UiTelemetry, now: () => number, screenId: string, entry: string): void {
  telemetry.emit({ name: "ui.screen.opened", screen_id: screenId, entry, navigation_id: `nav-${now()}` });
  telemetry.emit({ name: "ui.screen.loaded", screen_id: screenId, load_ms: 0, state: "ready", cache: "none" });
}
