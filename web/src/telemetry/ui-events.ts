// 界面埋点（06_data/03 §9）。事件字段用 snake_case，与事件目录一致；screen_id、action_id 是产品定义的稳定 ID。
export type UiEvent =
  | { readonly name: "ui.screen.opened"; readonly screen_id: string; readonly entry: string; readonly navigation_id: string }
  | {
      readonly name: "ui.screen.loaded";
      readonly screen_id: string;
      readonly load_ms: number;
      readonly state: "ready" | "error" | "disabled";
      readonly cache: "none";
    }
  | { readonly name: "ui.action.submitted"; readonly screen_id: string; readonly action_id: string; readonly request_id: string }
  | {
      readonly name: "ui.action.resulted";
      readonly action_id: string;
      readonly request_id: string;
      readonly result: "ok" | "error";
      readonly error_code: number;
    }
  | { readonly name: "character.creation.started"; readonly entry: string; readonly platform: string; readonly client_event_id: string }
  | {
      readonly name: "client.network.changed";
      readonly from: "ok" | "weak" | "reconnecting" | "down";
      readonly to: "ok" | "weak" | "reconnecting" | "down";
      readonly rtt_ms: number | null;
      /** 丢包率：客户端暂时测不到，上报 null（见 ISSUES：client.network.changed 的 loss 字段来源）。 */
      readonly loss: number | null;
      readonly reconnect: number;
    }
  | {
      readonly name: "combat.telegraph.visible";
      readonly skill_id: string;
      /** 服务端施法根事件 ID（十进制字符串），用来关联服务端的施放事件。 */
      readonly root_event_id: string;
      readonly visible_ms: number;
      /** 遮挡比例：客户端暂时测不到，上报 null（见 ISSUES：combat.telegraph.visible 的口径）。 */
      readonly occlusion_ratio: number | null;
      readonly fps_band: "high" | "mid" | "low";
    }
  | {
      readonly name: "client.performance.sampled";
      readonly sample_rate: number;
      readonly foreground: boolean;
      readonly scene: string;
      readonly fps_p50: number;
      readonly fps_low1: number;
      readonly memory_mb: number | null;
      readonly dpr?: number;
      readonly canvas_w?: number;
      readonly canvas_h?: number;
      readonly render_resolution?: number;
      readonly gpu_renderer?: string | null;
      readonly frame_cap?: number;
    }
  | { readonly name: "ui.error.presented"; readonly error_code: number; readonly recoverable: boolean; readonly retry_shown: boolean }
  // 以下 5 个 2026-12-14 由后端登记（2a5ed3eb），字段按 events.yaml。
  | {
      readonly name: "ui.confirm.decided";
      readonly screen_id: string;
      readonly confirm_type: string;
      /** 风险项编号，逗号分隔；没有风险项为空串（事件目录没有列表类型）。 */
      readonly risk_items: string;
      readonly cost?: number;
      readonly accepted: boolean;
      readonly cancel_reason?: string;
    }
  | { readonly name: "ui.flow.progressed"; readonly flow_id: string; readonly step: string; readonly elapsed_ms: number; readonly exit_reason?: string; readonly resume: boolean }
  | { readonly name: "asset.instance.inspected"; readonly instance_id: string; readonly entry_screen: string }
  | { readonly name: "navigation.route.result"; readonly target: string; readonly result: string; readonly recalc_count: number; readonly deviation_s: number }
  | { readonly name: "dialogue.line.presented"; readonly line_key: string; readonly speaker: string; readonly locale: string; readonly voice_state: string; readonly skip: boolean };

export interface UiTelemetry {
  emit(event: UiEvent): void;
}

export const noopTelemetry: UiTelemetry = { emit: () => undefined };

/** 事件缓冲：埋点上报通道接入前，开发时可从这里读到最近的事件。 */
export function createBufferedTelemetry(limit = 200): UiTelemetry & {
  readonly recent: () => readonly UiEvent[];
  readonly subscribe: (listener: (event: UiEvent) => void) => () => void;
} {
  const buf: UiEvent[] = [];
  const listeners = new Set<(event: UiEvent) => void>();
  return {
    emit(event) {
      buf.push(event);
      if (buf.length > limit) buf.shift();
      listeners.forEach((l) => l(event));
    },
    recent: () => [...buf],
    subscribe(listener) {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
  };
}
