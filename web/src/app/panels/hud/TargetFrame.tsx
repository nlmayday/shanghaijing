import type { ReactElement } from "react";
import { hasHudCopy, lookupHudCopy, th } from "../../../i18n/hud";
import { isResourceId, type ResourceId } from "../../../assets/manifest";
import { ArtImage } from "../../../ui/ArtImage";
import { sectArt } from "../roster/sect-art";
import { HudBar } from "./HudBar";
import { targetDisplayName, targetNameParts } from "./hud-model";
import type { HudIconRenderer, HudTarget } from "./hud-types";
import { HUD_ART, HudArt } from "./HudArt";
import { StatusIcons } from "./StatusIcons";

function TargetArt({ target }: { readonly target: HudTarget }): ReactElement | null {
  const art = targetArt(target);
  if (art === null) return null;
  return <ArtImage key={art.id} id={art.id} className={`hud-avatar__img ui-art--face${art.wide ? " ui-art--face-wide" : ""}`} />;
}

// 关系：怪物与木桩敌对；P1 玩家之间不可攻击（A 线目标合法性固定返回“玩家对玩家不可攻击”）。
function relationOf(target: HudTarget): "hostile" | "unattackable" {
  return target.kind === "player" ? "unattackable" : "hostile";
}

/**
 * 目标头像的图（按资源 ID 加载，不拼路径）：
 * - 怪物：服务端随外观下发的图鉴图 art_id（怪物模板配置，不按模板 ID 猜），横幅构图，取脸用宽图变体；
 *   没有 art_id（开发用怪等）或资源清单里没有这张图时走 CSS 兜底；
 * - 玩家：门派立绘（与自身框同一份 sect-art）；
 * - 木桩等其他：没有图，显示首字的 CSS 兜底。
 */
function targetArt(target: HudTarget): { readonly id: ResourceId; readonly wide: boolean } | null {
  if (target.kind === "player") {
    const art = sectArt(target.classId);
    return art === null ? null : { id: art.portrait, wide: false };
  }
  if (target.kind !== "monster" || target.artId === "") return null;
  return isResourceId(target.artId) ? { id: target.artId, wide: true } : null;
}

/** 异种词缀识别标记（P2-C15）：名字前缀之外再给一枚菱形“异种”标记，悬停写词缀名。 */
function VariantMark({ affixNameKey }: { readonly affixNameKey: string }): ReactElement | null {
  if (affixNameKey === "") return null;
  return (
    <span className="hud-target__variant" data-testid="hud-target-variant" title={hasHudCopy(affixNameKey) ? lookupHudCopy(affixNameKey) : ""}>
      {th("loc.ui.hud.target.variant")}
    </span>
  );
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
  const parts = targetNameParts(target);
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
        <TargetArt target={target} />
        <HudArt id={HUD_ART.avatarRing} slot="avatar-ring" icon={icon} />
      </span>
      <div className="hud-target__main">
        <div className="hud-target__head">
          <span className="hud-target__name" data-testid="hud-target-name">
            {parts.affix !== "" ? (
              <span className="hud-target__affix" data-testid="hud-target-affix" data-rank={target.rank ?? ""}>
                {parts.affix}
              </span>
            ) : null}
            {parts.base}
          </span>
          <VariantMark affixNameKey={target.affixNameKey ?? ""} />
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
          shield={target.shield}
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
          {target.returning ? (
            <span className="hud-target__returning" data-testid="hud-target-returning">
              {th("loc.ui.hud.target.returning")}
            </span>
          ) : null}
          <StatusIcons statuses={target.statuses} icon={icon} />
        </div>
      </div>
    </div>
  );
}
