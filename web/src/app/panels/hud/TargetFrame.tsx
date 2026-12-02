import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import { HudBar } from "./HudBar";
import { targetDisplayName } from "./hud-model";
import type { HudIconRenderer, HudTarget } from "./hud-types";
import { StatusIcons } from "./StatusIcons";

// 关系：怪物与木桩敌对；P1 玩家之间不可攻击（A 线目标合法性固定返回“玩家对玩家不可攻击”）。
function relationOf(target: HudTarget): "hostile" | "unattackable" {
  return target.kind === "player" ? "unattackable" : "hostile";
}

// UI-HUD-002 目标信息（DEC-2026-167：自身框的缩小版，紧挨自身框右侧）：小圆头像、名称、层级、生命、距离。层级取服务端在外观里下发的 rank（DEC-2026-124③），玩家与木桩留空。
export function TargetFrame({
  target,
  icon,
}: {
  readonly target: HudTarget | null;
  readonly icon: HudIconRenderer;
}): ReactElement {
  if (target === null) {
    return (
      <div
        className="hud-target hud-target--empty"
        data-testid="hud-target"
        aria-label={th("loc.ui.hud.target.label")}
      >
        <span className="hud-target__empty">
          {th("loc.ui.hud.target.empty")}
        </span>
      </div>
    );
  }
  const relation = relationOf(target);
  const name = targetDisplayName(target);
  return (
    <div
      className="hud-target"
      data-testid="hud-target"
      data-relation={relation}
      aria-label={th("loc.ui.hud.target.label")}
    >
      <span
        className="hud-avatar"
        data-size="small"
        data-relation={relation}
        role="img"
        aria-label={th("loc.ui.hud.target.avatar")}
      >
        <span className="hud-avatar__glyph" aria-hidden="true">
          {Array.from(name)[0] ?? ""}
        </span>
      </span>
      <div className="hud-target__main">
        <div className="hud-target__head">
          <span className="hud-target__name" data-testid="hud-target-name">
            {name}
          </span>
          <span className="hud-target__rank" data-testid="hud-target-rank">
            {target.rank === null
              ? ""
              : th(`loc.ui.hud.target.rank.${target.rank}`)}
          </span>
          <span className="hud-target__relation">
            <span className="hud-target__mark" aria-hidden="true" />
            {th(`loc.ui.hud.target.relation.${relation}`)}
          </span>
        </div>
        <HudBar
          kind="hp"
          label={th("loc.ui.hud.target.hp")}
          value={target.hp}
          max={target.hpMax}
          {...(target.shield > 0
            ? {
                shieldText: th("loc.ui.hud.target.shield", {
                  value: target.shield,
                }),
              }
            : {})}
        />
        <div className="hud-target__foot">
          <span className="hud-target__distance">
            {th("loc.ui.hud.target.distance", { meters: target.distanceM })}
          </span>
          <StatusIcons statuses={target.statuses} icon={icon} />
        </div>
      </div>
    </div>
  );
}
