import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import { Button } from "../../../ui/Button";
import { HUD_ICONS, respawnButtonOf, respawnPointText, targetDisplayName } from "./hud-model";
import type { HudDeath, HudIconRenderer, NetLevel } from "./hud-types";

interface DeathPanelProps {
  readonly death: HudDeath;
  readonly net: NetLevel;
  readonly icon: HudIconRenderer;
  readonly onRespawn: () => void;
  /** 样张页里就地显示，不盖住整个画面。 */
  readonly inline?: boolean;
  /** 样张页专用：展示“复活成功”那一瞬的按钮；正式界面里复活生效后整个面板就消失了。 */
  readonly preview?: "success";
}

// UI-HUD-006 死亡与复活。复活点名称取服务端下发的文案键（ISS-157），没给时显示“就近复活点”；P1 没有死亡损失，损失明细与保护状态两栏留到 P4。
// 复活点位置、恢复比例与保护时长都由服务端结算，这里只显示结果，不做任何复活规则的计算。
export function DeathPanel({ death, net, icon, onRespawn, inline = false, preview }: DeathPanelProps): ReactElement {
  const button = respawnButtonOf(death, net);
  const point = respawnPointText(death.pointNameKey);
  return (
    <div className={`hud-death${inline ? " hud-death--inline" : ""}`} data-testid="hud-death" role="dialog" aria-label={th("loc.ui.hud.death.label")}>
      {/* 居中压暗、大字标题、击杀者一行、窗口材质的信息块、大号主按钮（界面改造第四步，总指挥 2026-12-25）。 */}
      <div className="hud-death__card">
        <p className="hud-death__title">
          <span className="hud-death__icon">{icon(HUD_ICONS.death, th("loc.ui.hud.death.title"))}</span>
          <span>{th("loc.ui.hud.death.title")}</span>
        </p>
        {death.killer === null ? null : (
          <p className="hud-death__killer" data-testid="hud-death-killer">
            {th("loc.ui.hud.death.killed_by", { name: targetDisplayName(death.killer) })}
          </p>
        )}
        <div className="hud-death__info">
          <p className="hud-death__row" data-testid="hud-death-point">
            <span className="hud-death__icon">{icon(HUD_ICONS.respawn, th("loc.ui.hud.death.point"))}</span>
            <span>{point}</span>
          </p>
          <p className="hud-death__row hud-death__row--quiet" data-testid="hud-death-no-loss">
            {th("loc.ui.hud.death.no_loss")}
          </p>
        </div>
        <Button label={th("loc.ui.hud.death.respawn")} size="hero" onPress={() => onRespawn()} {...(preview === "success" ? { state: "success" as const } : button)} />
      </div>
    </div>
  );
}
