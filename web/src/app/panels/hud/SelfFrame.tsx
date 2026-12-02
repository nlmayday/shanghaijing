import type { ReactElement } from "react";
import { hasCopy, lookupCopy } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { HudBar } from "./HudBar";
import { HUD_ICONS, realmNodeLabel } from "./hud-model";
import type { HudIconRenderer, HudView } from "./hud-types";
import { HUD_ART, HudArt } from "./HudArt";
import { StatusIcons } from "./StatusIcons";

/** 门派 ID → 头像圈用的门派色（tokens 的 --sect-*）；认不出的门派用通用描边。 */
const SECTS: Readonly<Record<string, string>> = { qmj: "qingming", zyw: "zhenyue", bcd: "baicao", wly: "wanling" };

/** 门派名（主文案表 loc.class.<id>.name）；没有文案时为“未知门派”。 */
export function sectName(classId: string): string {
  const key = `loc.class.${classId}.name`;
  return hasCopy(key) ? lookupCopy(key) : th("loc.ui.hud.self.sect_unknown");
}

/** 头像圈：门派色圆环加门派名首字（头像素材到位前的替身）。 */
export function SectAvatar({ classId, size, icon }: { readonly classId: string; readonly size: "large" | "small"; readonly icon?: HudIconRenderer }): ReactElement {
  const name = sectName(classId);
  return (
    <span className="hud-avatar" data-size={size} data-sect={SECTS[classId] ?? "none"} role="img" aria-label={th("loc.ui.hud.self.avatar", { sect: name })}>
      <span className="hud-avatar__glyph" aria-hidden="true">
        {Array.from(name)[0] ?? ""}
      </span>
      {icon !== undefined ? <HudArt id={HUD_ART.avatarRing} slot="avatar-ring" icon={icon} /> : null}
    </span>
  );
}

// UI-HUD-001 左上自身框（DEC-2026-167 方案 C）：大圆头像框（门派色圈）带境界角标，右侧名字、生命与灵力横条（条上居中写当前/上限），
// 下一行增益图标。加载、错误、倒下（禁用）各有独立呈现。
export function SelfFrame({ view, icon, showStatuses = true }: { readonly view: HudView; readonly icon: HudIconRenderer; readonly showStatuses?: boolean }): ReactElement {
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
  const realm = realmNodeLabel(self.realmNode);
  return (
    <div className="hud-self" data-testid="hud-self" data-alive={self.alive} aria-label={th("loc.ui.hud.self.label")}>
      <span className="hud-self__portrait">
        <SectAvatar classId={self.classId} size="large" icon={icon} />
        <span className="hud-self__badge" title={th("loc.ui.hud.self.level", { realm })}>
          {realm}
        </span>
      </span>
      <div className="hud-self__main">
        <div className="hud-self__head">
          <span className="hud-self__name">{self.name}</span>
          {self.alive ? null : (
            <span className="hud-self__dead">
              <span className="hud-self__dead-icon">{icon(HUD_ICONS.death, th("loc.ui.hud.self.dead"))}</span>
              <span>{th("loc.ui.hud.self.dead")}</span>
            </span>
          )}
        </div>
        <HudBar kind="hp" label={th("loc.ui.hud.self.hp")} value={self.hp} max={self.hpMax} {...(self.shield > 0 ? { shieldText: th("loc.ui.hud.self.shield", { value: self.shield }) } : {})} />
        <HudBar kind="mp" label={th("loc.ui.hud.self.mp")} value={self.mp} max={self.mpMax} />
        <div className="hud-self__buffs" data-testid="hud-self-buffs">
          {showStatuses ? <StatusIcons statuses={self.statuses} icon={icon} /> : null}
        </div>
      </div>
    </div>
  );
}
