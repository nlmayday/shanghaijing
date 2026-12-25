// 非技能伤害区域的地面预警（P2-C23；S07d，ISS-332）：回响的额外一击、裂地的死亡区域，以后首领机制也走它。
// 只按服务端给的形状画，从 starts_at 显示到 lands_at（服务端时刻），到点自己撤，没有结束事件；不按怪物或词缀写分支，命中不在客户端算。
import type { GroundWarning, WarningShape } from "../../gen/shj/v1/world_combat_pb";

export interface GroundWarningView {
  readonly warningId: bigint;
  /** 来源实体；没有为 0（裂地时是已死的怪，可能不在视野里）。 */
  readonly sourceId: bigint;
  readonly shape: WarningShape;
  readonly cueId: string;
  /** 已显示的比例，0 到 1。 */
  readonly progress: number;
  readonly remainingMs: number;
  /** 整段预警时长（毫秒）。 */
  readonly windupMs: number;
}

export function groundWarningViews(warnings: ReadonlyMap<bigint, GroundWarning>, serverNowMs: number): GroundWarningView[] {
  const out: GroundWarningView[] = [];
  for (const w of warnings.values()) {
    const starts = Number(w.startsAtUnixMs);
    const lands = Number(w.landsAtUnixMs);
    if (w.shape === undefined || serverNowMs < starts || serverNowMs >= lands) continue;
    const windupMs = lands - starts;
    out.push({ warningId: w.warningId, sourceId: w.sourceEntityId, shape: w.shape, cueId: w.shape.cueId, progress: (serverNowMs - starts) / windupMs, remainingMs: lands - serverNowMs, windupMs });
  }
  return out;
}
