import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import { Button } from "../../../ui/Button";
import { NetIcon } from "./hud-icons";
import type { HudLink, NetLevel } from "./hud-types";

interface NetBadgeProps {
  readonly level: NetLevel;
  readonly link: HudLink;
}

// UI-HUD-009 右上的网络徽标：档位图标，在线时旁边写真实往返时延（心跳测得，“36毫秒”）；还没测到时写“—”。
export function NetBadge({ level, link }: NetBadgeProps): ReactElement {
  const label = th(`loc.ui.hud.net.${level}`);
  const online = level === "ok" || level === "weak";
  return (
    <div className="hud-net" data-testid="hud-net" data-level={level} role="status" aria-label={label} title={label}>
      <NetIcon level={level} />
      {online ? (
        <span className="hud-net__rtt" data-testid="hud-net-rtt">
          {link.rttMs === null ? th("loc.ui.hud.net.unknown") : th("loc.ui.hud.net.rtt", { ms: link.rttMs })}
        </span>
      ) : null}
    </div>
  );
}

interface NetBannerProps {
  readonly level: NetLevel;
  readonly link: HudLink;
  readonly onRetry: () => void;
}

// 重连中与已断开时的横幅。重连中只说明进度；自动重连放弃后给“重试连接”。
// 重连期间界面保留旧数据，技能键与复活按钮由各自的禁用原因挡住（见 hud-model）。
export function NetBanner({ level, link, onRetry }: NetBannerProps): ReactElement {
  const text = level === "reconnecting" ? th("loc.ui.hud.net.banner_reconnecting", { attempt: link.attempt }) : th("loc.ui.hud.net.banner_down");
  return (
    <div className="hud-banner" data-testid="hud-net-banner" data-level={level} role="status" aria-live="polite">
      <span className="hud-banner__text">{text}</span>
      {link.canRetry ? <Button label={th("loc.ui.hud.net.retry")} variant="secondary" state="idle" onPress={() => onRetry()} /> : null}
    </div>
  );
}

/** 有新版本：顶部一条不挡操作的提示，点按钮才刷新（不强制，免得打断战斗）。 */
export function UpdateBanner({ onReload }: { readonly onReload: () => void }): ReactElement {
  return (
    <div className="hud-banner" data-testid="hud-update-banner" data-level="update" role="status" aria-live="polite">
      <span className="hud-banner__text">{th("loc.ui.hud.net.new_build")}</span>
      <Button label={th("loc.ui.hud.net.reload")} variant="secondary" state="idle" onPress={() => onReload()} />
    </div>
  );
}

interface LostDialogProps {
  readonly lost: NonNullable<HudLink["lost"]>;
  readonly onBackToLogin: () => void;
  readonly inline?: boolean;
}

function lostCopy(lost: NonNullable<HudLink["lost"]>): { readonly title: string; readonly hint: string } {
  if (lost === "taken-over") return { title: th("loc.ui.hud.net.taken_over"), hint: th("loc.ui.hud.net.taken_over_hint") };
  if (lost === "other-window") return { title: th("loc.ui.hud.net.other_window"), hint: th("loc.ui.hud.net.other_window_hint") };
  return { title: th("loc.ui.hud.net.session_ended"), hint: th("loc.ui.hud.net.session_ended_hint") };
}

// 被顶号、登录失效、在另一个窗口连接：连接已被服务端终止，不再重连，只能回登录页。
export function LostDialog({ lost, onBackToLogin, inline = false }: LostDialogProps): ReactElement {
  const { title, hint } = lostCopy(lost);
  return (
    <div className={`hud-lost${inline ? " hud-lost--inline" : ""}`} data-testid="hud-lost" role="alertdialog" aria-label={title}>
      <div className="hud-death__card">
        <p className="hud-death__title">{title}</p>
        <p className="hud-death__row hud-death__row--quiet">{hint}</p>
        <Button label={th("loc.ui.hud.net.back_login")} size="combat" state="idle" onPress={() => onBackToLogin()} />
      </div>
    </div>
  );
}
