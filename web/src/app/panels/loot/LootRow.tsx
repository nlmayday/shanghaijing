// 拾取列表的一条（P2-C13，UI-HUD-004）：两行（总指挥意见）。第一行品阶标记（形状加文字，不只靠颜色）、名称、数量、品阶、绑定；
// 第二行归属与状态（禁用原因或保护剩余）、总剩余；拾取按钮靠右。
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
  if (block === "protected") return drop.personal === true ? tl("loc.ui.loot.block.personal") : tl("loc.ui.loot.block.protected", { seconds: protectLeftS(drop, nowMs) });
  return tl("loc.ui.loot.block.bag_full");
}

function pickButton(block: PickBlock | null, why: string | null, pending: boolean, onPress: (requestId: string) => void): ReactElement {
  const label = tl("loc.ui.loot.pick");
  const common = { label, onPress, variant: "secondary", hideNote: true } as const;
  let props: ButtonProps;
  if (block !== null && why !== null) props = { ...common, state: "disabled", disabledReason: why };
  else props = { ...common, state: pending ? "pending" : "idle" };
  return <Button {...props} />;
}

/** 第二行：归属与状态，加总剩余。保护剩余只对他人的掉落有意义（挡住的是自己），自己的不显示。 */
function StatusLine({ drop, nowMs, block }: { readonly drop: LootDrop; readonly nowMs: number; readonly block: PickBlock | null }): ReactElement {
  return (
    <span className="hud-loot__line hud-loot__meta">
      <span className="hud-loot__owner" data-owner={drop.owner}>
        {tl(`loc.ui.loot.owner.${drop.owner}`)}
      </span>
      {/* 背包满由列表顶部的横幅说明，行里不重复；被保护挡住时只写保护剩余，保护结束后再显示总剩余。 */}
      {block === "protected" ? <span className="hud-loot__why">{drop.personal === true ? tl("loc.ui.loot.personal") : tl("loc.ui.loot.protect", { seconds: protectLeftS(drop, nowMs) })}</span> : null}
      {block === "protected" ? null : <span className="hud-loot__expire">{tl("loc.ui.loot.expire", { seconds: secondsLeft(drop.expiresAtMs, nowMs) })}</span>}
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
      title={why ?? undefined}
      style={cssVars({ "--loot-color": `var(--q-${drop.quality})`, "--mark-shape": `var(--q-${drop.quality}-mark)` })}
    >
      <span className="hud-loot__text">
        <span className="hud-loot__line hud-loot__head">
          <span className="hud-loot__mark" aria-hidden="true" />
          <span className="hud-loot__name">{drop.name}</span>
          {drop.count > 1 ? <span>{tl("loc.ui.loot.count", { count: drop.count })}</span> : null}
          <span className="hud-loot__quality">{t(`loc.ui.quality.${drop.quality}`)}</span>
          {drop.bound ? <span className="hud-loot__tag">{tl("loc.ui.loot.bound")}</span> : null}
          {drop.riskSoul ? <span className="hud-loot__tag hud-loot__tag--risk">{tl("loc.ui.loot.risk_soul")}</span> : null}
        </span>
        <StatusLine drop={drop} nowMs={nowMs} block={block} />
      </span>
      {pickButton(block, why, pending, (requestId) => onPick(drop.dropId, requestId))}
    </li>
  );
}
