// P2-A18 护送提示：屏幕上方居中一条，写护送阶段、检查点进度；离太远时警示样式加剩余秒数，结束时写结果。
// 全部取服务端私发的 EscortStateChanged（escort-hud.ts 换算），客户端不判断距离。
import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import type { HudEscort } from "./hud-types";

function textOf(e: HudEscort): string {
  switch (e.phase) {
    case "too_far":
      return th("loc.ui.hud.escort.too_far", { seconds: e.leftS });
    case "waiting":
      return th("loc.ui.hud.escort.waiting");
    case "recovering":
      return th("loc.ui.hud.escort.recovering");
    case "ended":
      return e.end === null ? "" : th(`loc.ui.hud.escort.end.${e.end}`);
    default:
      return th("loc.ui.hud.escort.following");
  }
}

export function EscortBanner({ escort }: { readonly escort: HudEscort }): ReactElement {
  const ended = escort.phase === "ended";
  return (
    <div className="hud-escort" data-testid="hud-escort" data-phase={escort.phase} data-end={escort.end ?? undefined} role={escort.phase === "too_far" ? "alert" : "status"}>
      <span className="hud-escort__text">{textOf(escort)}</span>
      {ended ? null : <span className="hud-escort__progress">{th("loc.ui.hud.escort.progress", { reached: escort.reached, count: escort.count })}</span>}
    </div>
  );
}
