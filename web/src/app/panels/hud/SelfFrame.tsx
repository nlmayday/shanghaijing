import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import { HudBar } from "./HudBar";
import { HUD_ICONS, realmNodeLabel } from "./hud-model";
import type { HudIconRenderer, HudView } from "./hud-types";

// UI-HUD-001 左上：名称、境界节点、生命、灵力。加载、错误、倒下（禁用）各有独立呈现。
export function SelfFrame({ view, icon }: { readonly view: HudView; readonly icon: HudIconRenderer }): ReactElement {
  const { self } = view;
  if (self === null) {
    return view.phase === "error" ? (
      <div className="hud-self hud-self--note hud-self--error" data-testid="hud-self" role="alert">
        {th("loc.ui.hud.error")}
      </div>
    ) : (
      <div className="hud-self hud-self--note" data-testid="hud-self" role="status" aria-live="polite">
        {th("loc.ui.hud.loading")}
      </div>
    );
  }
  return (
    <div className="hud-self" data-testid="hud-self" data-alive={self.alive} aria-label={th("loc.ui.hud.self.label")}>
      <div className="hud-self__head">
        <span className="hud-self__name">{self.name}</span>
        {self.alive ? (
          <span className="hud-self__realm">{realmNodeLabel(self.realmNode)}</span>
        ) : (
          <span className="hud-self__dead">
            <span className="hud-self__dead-icon">
              {icon(HUD_ICONS.death, th("loc.ui.hud.self.dead"))}
            </span>
            <span>{th("loc.ui.hud.self.dead")}</span>
          </span>
        )}
      </div>
      <HudBar
        kind="hp"
        label={th("loc.ui.hud.self.hp")}
        value={self.hp}
        max={self.hpMax}
        {...(self.shield > 0 ? { shieldText: th("loc.ui.hud.self.shield", { value: self.shield }) } : {})}
      />
      <HudBar kind="mp" label={th("loc.ui.hud.self.mp")} value={self.mp} max={self.mpMax} />
    </div>
  );
}
