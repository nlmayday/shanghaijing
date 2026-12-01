// 拾取列表的一条（P2-C13，UI-HUD-004）：品阶标记（形状加文字，不只靠颜色）、名称、归属、保护剩余、总剩余、禁用原因、拾取按钮。
import type { ReactElement } from "react";
import { t } from "../../../i18n";
import { tl } from "../../../i18n/loot";
import { Button, type ButtonProps } from "../../../ui/Button";
import { cssVars } from "../../../ui/css-vars";
import { pickBlock, protectLeftS, secondsLeft, type LootDrop, type PickBlock } from "./loot-model";

export interface LootRowProps {
  readonly drop: LootDrop;
  readonly nowMs: number;
  readonly bagFull: boolean;
  readonly pending: boolean;
  readonly urgent: boolean;
  readonly onPick: (dropId: string, requestId: string) => void;
}

function blockText(block: PickBlock, drop: LootDrop, nowMs: number): string {
  return block === "protected" ? tl("loc.ui.loot.block.protected", { seconds: protectLeftS(drop, nowMs) }) : tl("loc.ui.loot.block.bag_full");
}

function pickButton(block: PickBlock | null, why: string | null, pending: boolean, onPress: (requestId: string) => void): ReactElement {
  const label = tl("loc.ui.loot.pick");
  const common = { label, onPress, variant: "secondary", hideNote: true } as const;
  let props: ButtonProps;
  if (block !== null && why !== null) props = { ...common, state: "disabled", disabledReason: why };
  else props = { ...common, state: pending ? "pending" : "idle" };
  return <Button {...props} />;
}

/** 归属、保护剩余、总剩余。被保护挡住时保护剩余写在原因里，这里不重复。 */
function Meta({ drop, nowMs, blocked }: { readonly drop: LootDrop; readonly nowMs: number; readonly blocked: boolean }): ReactElement {
  const protect = blocked ? 0 : protectLeftS(drop, nowMs);
  return (
    <span className="hud-loot__meta">
      <span className="hud-loot__owner" data-owner={drop.owner}>
        {tl(`loc.ui.loot.owner.${drop.owner}`)}
      </span>
      {protect > 0 ? <span>{tl("loc.ui.loot.protect", { seconds: protect })}</span> : null}
      <span className="hud-loot__expire">{tl("loc.ui.loot.expire", { seconds: secondsLeft(drop.expiresAtMs, nowMs) })}</span>
    </span>
  );
}

export function LootRow({ drop, nowMs, bagFull, pending, urgent, onPick }: LootRowProps): ReactElement {
  const block = pickBlock(drop, { nowMs, bagFull });
  const why = block === null ? null : blockText(block, drop, nowMs);
  return (
    <li
      className="hud-loot__row"
      data-testid={`loot-row-${drop.dropId}`}
      data-quality={drop.quality}
      data-owner={drop.owner}
      data-urgent={urgent || undefined}
      data-blocked={block ?? undefined}
      style={cssVars({ "--loot-color": `var(--q-${drop.quality})`, "--mark-shape": `var(--q-${drop.quality}-mark)` })}
    >
      <span className="hud-loot__mark" aria-hidden="true" />
      <span className="hud-loot__text">
        <span className="hud-loot__head">
          <span className="hud-loot__name">{drop.name}</span>
          {drop.count > 1 ? <span>{tl("loc.ui.loot.count", { count: drop.count })}</span> : null}
          <span className="hud-loot__quality">{t(`loc.ui.quality.${drop.quality}`)}</span>
          {drop.bound ? <span className="hud-loot__tag">{tl("loc.ui.loot.bound")}</span> : null}
          {drop.riskSoul ? <span className="hud-loot__tag hud-loot__tag--risk">{tl("loc.ui.loot.risk_soul")}</span> : null}
        </span>
        <Meta drop={drop} nowMs={nowMs} blocked={block === "protected"} />
        {why !== null ? <span className="hud-loot__why">{why}</span> : null}
      </span>
      {pickButton(block, why, pending, (requestId) => onPick(drop.dropId, requestId))}
    </li>
  );
}
