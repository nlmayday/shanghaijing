// P2-A18 护送的 HUD 提示：只把服务端私发的 EscortStateChanged 换成显示用的阶段与剩余秒数。
// 距离判断、放弃时刻都由服务端给；这里只用服务端绝对时刻算还剩几秒（AGENTS.md §4 保存绝对时刻）。
import { EscortEnd, EscortState } from "../gen/shj/v1/world_progress_pb";
import hudConfig from "../app/panels/hud/hud-config.json";
import type { EscortView } from "../state/world/types";

import type { EscortEndKind, EscortPhase, HudEscort } from "../app/panels/hud/hud-types";

const MS_PER_S = 1000;

const END_KINDS: ReadonlyMap<EscortEnd, EscortEndKind> = new Map([
  [EscortEnd.SUCCESS, "success"],
  [EscortEnd.ABANDONED_TOO_FAR, "abandoned_too_far"],
  [EscortEnd.ESCORTER_DIED, "escorter_died"],
  [EscortEnd.OBJECTIVE_GONE, "objective_gone"],
]);

function phaseOf(v: EscortView): EscortPhase | null {
  switch (v.state) {
    case EscortState.FOLLOWING:
      return v.abandonAtUnixMs > 0 ? "too_far" : "following";
    case EscortState.WAITING:
      return "waiting";
    case EscortState.RECOVERING:
      return "recovering";
    case EscortState.ENDED:
      return "ended";
    default:
      return null;
  }
}

export function escortHudOf(v: EscortView | null, serverUnixMs: number | null): HudEscort | null {
  if (v === null || serverUnixMs === null) return null;
  const phase = phaseOf(v);
  if (phase === null) return null;
  if (phase === "ended" && serverUnixMs - v.atUnixMs >= hudConfig.escortEndShowMs) return null;
  const leftS = phase === "too_far" ? Math.max(0, Math.ceil((v.abandonAtUnixMs - serverUnixMs) / MS_PER_S)) : 0;
  const end = phase === "ended" ? (END_KINDS.get(v.endReason) ?? null) : null;
  return { phase, reached: v.checkpointsReached, count: v.checkpointCount, leftS, end };
}
