// 预警跟踪（P1-C11）：从状态层各实体的 casting 里找出带预警的施法，决定每一帧显示哪些、显示多久。
// 显示时长 = 服务端给的前摇剩余时间 − 网络延迟估计（不因延迟而延长真实前摇）；施法结束（casting 清空）立即撤掉。
// 起点取第一次看到该施法的那一帧（与消息到达最多差一帧）；update 之后调用方应在同一帧画出 views。
import type { CastStarted, WarningShape } from "../../gen/shj/v1/world_combat_pb";

export interface CastSource {
  readonly entityId: bigint;
  readonly casting: CastStarted | null;
}

export interface TelegraphView {
  readonly rootEventId: bigint;
  readonly casterId: bigint;
  readonly skillId: string;
  readonly shape: WarningShape;
  /** 预警表现资源键；空表示默认表现（注册表随 P1-C15）。 */
  readonly cueId: string;
  /** 施放者不是自己。 */
  readonly hostile: boolean;
  /** 已显示的比例，0 到 1。 */
  readonly progress: number;
  /** 技能的整段前摇（毫秒，服务端下发）；中央提示按门槛过滤用。 */
  readonly windupMs: number;
  /** 服务端的重型技能标记（CastStarted.heavy）：中央提示按它过滤。 */
  readonly heavy: boolean;
  /** 还剩多少毫秒撤下（= 显示时长 − 已显示）；关键提示的倒计时用。 */
  readonly remainingMs: number;
}

export interface TelegraphEnd {
  readonly rootEventId: bigint;
  readonly skillId: string;
  /** 实际显示了多少毫秒。 */
  readonly visibleMs: number;
}

export interface TelegraphUpdate {
  readonly views: readonly TelegraphView[];
  readonly ended: readonly TelegraphEnd[];
}

export interface TelegraphTracker {
  update(sources: readonly CastSource[], selfId: bigint | null, nowMs: number, latencyMs: number): TelegraphUpdate;
}

interface Tracked {
  readonly startedAtMs: number;
  readonly durationMs: number;
  readonly skillId: string;
  /** 已撤下（到点，或从未可见）：之后不再显示、不再上报。 */
  retired: boolean;
}

export function createTelegraphTracker(): TelegraphTracker {
  const tracked = new Map<bigint, Tracked>();
  return {
    update(sources, selfId, nowMs, latencyMs) {
      const views: TelegraphView[] = [];
      const ended: TelegraphEnd[] = [];
      const present = new Set<bigint>();
      for (const { casting } of sources) {
        const shape = casting?.warning;
        if (!casting || !shape) continue;
        const key = casting.rootEventId;
        present.add(key);
        let entry = tracked.get(key);
        if (!entry) {
          const durationMs = Math.max(0, casting.windupRemainingMs - latencyMs);
          entry = { startedAtMs: nowMs, durationMs, skillId: casting.skillId, retired: durationMs === 0 };
          tracked.set(key, entry);
        }
        if (entry.retired) continue;
        const elapsed = nowMs - entry.startedAtMs;
        if (elapsed >= entry.durationMs) {
          entry.retired = true;
          ended.push({ rootEventId: key, skillId: entry.skillId, visibleMs: elapsed });
          continue;
        }
        views.push({
          rootEventId: key,
          casterId: casting.casterEntityId,
          skillId: casting.skillId,
          shape,
          cueId: shape.cueId,
          hostile: selfId === null || casting.casterEntityId !== selfId,
          progress: elapsed / entry.durationMs,
          remainingMs: entry.durationMs - elapsed,
          windupMs: casting.windupMs,
          heavy: casting.heavy,
        });
      }
      for (const [key, entry] of tracked) {
        if (present.has(key)) continue;
        if (!entry.retired) ended.push({ rootEventId: key, skillId: entry.skillId, visibleMs: nowMs - entry.startedAtMs });
        tracked.delete(key);
      }
      return { views, ended };
    },
  };
}
