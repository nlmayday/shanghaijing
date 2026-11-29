import type { ReactElement } from "react";

interface HudBarProps {
  readonly kind: "hp" | "mp";
  readonly label: string;
  readonly value: number;
  readonly max: number;
  /** 护盾文案（已过文案表）；没有护盾时不传。 */
  readonly shieldText?: string;
}

// HUD 用的紧凑数值条：数值叠在条上，数据来自服务端下发的原值。
export function HudBar({ kind, label, value, max, shieldText }: HudBarProps): ReactElement {
  const ratio = max > 0 ? Math.min(1, Math.max(0, value / max)) : 0;
  return (
    <div className="hud-bar" data-kind={kind} role="progressbar" aria-label={label} aria-valuemin={0} aria-valuemax={max} aria-valuenow={value}>
      <span className="hud-bar__fill" style={{ width: `${ratio * 100}%` }} />
      <span className="hud-bar__text">{`${value} / ${max}`}</span>
      {shieldText ? <span className="hud-bar__shield">{shieldText}</span> : null}
    </div>
  );
}
