import type { ReactElement } from "react";
import { hasCopy, lookupCopy } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { ArtImage } from "../../../ui/ArtImage";
import { sectArt } from "../roster/sect-art";
import { HudBar } from "./HudBar";
import { HUD_ICONS, realmNodeLabel } from "./hud-model";
import type { HudIconRenderer, HudView } from "./hud-types";
import { HUD_ART, HudArt } from "./HudArt";

/** 门派名（主文案表 loc.class.<id>.name）；没有文案时为“未知门派”。 */
export function sectName(classId: string): string {
  const key = `loc.class.${classId}.name`;
  return hasCopy(key) ? lookupCopy(key) : th("loc.ui.hud.self.sect_unknown");
}

/**
 * 头像圈：门派立绘按资源 ID 加载、放大取脸（与选角页同一份 sect-art 与 .ui-art--face 取脸样式）；
 * 图没到时显示门派名首字。外圈先用 CSS 鎏金圈，外圈装饰图（V002）到了由 HudArt 盖上。
 */
export function SectAvatar({ classId, icon }: { readonly classId: string; readonly icon?: HudIconRenderer }): ReactElement {
  const name = sectName(classId);
  const art = sectArt(classId);
  return (
    <span className="hud-avatar" data-size="large" data-sect={art?.tone ?? "none"} role="img" aria-label={th("loc.ui.hud.self.avatar", { sect: name })}>
      <span className="hud-avatar__glyph" aria-hidden="true">
        {Array.from(name)[0] ?? ""}
      </span>
      {art !== null ? <ArtImage id={art.portrait} className="hud-avatar__img ui-art--face" /> : null}
      {icon !== undefined ? <HudArt id={HUD_ART.avatarRing} slot="avatar-ring" icon={icon} /> : null}
    </span>
  );
}

function SelfNote({ error }: { readonly error: boolean }): ReactElement {
  return error ? (
    <div className="hud-self hud-self--note hud-self--error" data-testid="hud-self" role="alert">
      {th("loc.ui.hud.error")}
    </div>
  ) : (
    <div className="hud-self hud-self--note" data-testid="hud-self" role="status" aria-live="polite">
      {th("loc.ui.hud.loading")}
    </div>
  );
}

// UI-HUD-001 左上自身框（DEC-2026-167 方案 C）：一块面板里，大圆头像在左；名字（大字号）与境界并排在上，
// 生命与灵力横条从头像右缘伸出（鎏金细边、尾端斜切，数字在条内居中）。增益一排在条下方另一格（self-status）。
// 加载、错误、倒下（禁用）各有独立呈现。
export function SelfFrame({ view, icon }: { readonly view: HudView; readonly icon: HudIconRenderer }): ReactElement {
  const { self } = view;
  if (self === null) return <SelfNote error={view.phase === "error"} />;
  const realm = realmNodeLabel(self.realmNode);
  return (
    <div className="hud-self" data-testid="hud-self" data-alive={self.alive} aria-label={th("loc.ui.hud.self.label")}>
      <span className="hud-self__portrait">
        <SectAvatar classId={self.classId} icon={icon} />
      </span>
      <div className="hud-self__main">
        <div className="hud-self__head">
          <span className="hud-self__name">{self.name}</span>
          {realm !== "" ? (
            <span className="hud-self__realm" data-testid="hud-self-realm" title={th("loc.ui.hud.self.level", { realm })}>
              {realm}
            </span>
          ) : null}
          {self.alive ? null : (
            <span className="hud-self__dead">
              <span className="hud-self__dead-icon">{icon(HUD_ICONS.death, th("loc.ui.hud.self.dead"))}</span>
              <span>{th("loc.ui.hud.self.dead")}</span>
            </span>
          )}
        </div>
        <HudBar kind="hp" label={th("loc.ui.hud.self.hp")} value={self.hp} max={self.hpMax} shield={self.shield} {...(self.shield > 0 ? { shieldText: th("loc.ui.hud.self.shield", { value: self.shield }) } : {})} />
        <HudBar kind="mp" label={th("loc.ui.hud.self.mp")} value={self.mp} max={self.mpMax} />
      </div>
    </div>
  );
}
