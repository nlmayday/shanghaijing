// 技能栏里放物品的格（P2-C17）：空的可放格，和已放入消耗品的格。
// 数量与冷却都是服务端给的值（HudHotbarCell）；这里只显示，按键与点击只报告“使用”的意图。
import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import { ItemSlot } from "../../../ui/ItemSlot";
import { LazyItemHoverTip } from "../../../ui/LazyItemHoverTip";
import type { ItemDragPayload } from "../../../ui/item-drag";
import { skillCellId } from "./hud-layout";
import { Slot } from "./HudSlot";
import { useItemDrop } from "./hotbar-input";
import type { HudHotbarCell } from "./hotbar-types";
import "./hotbar.css";

export interface HotbarCellProps {
  readonly keyName: string;
  /** 放进来的物品；null 为空格。 */
  readonly cell: HudHotbarCell | null;
  /** 这一格正在显示的提示文字（原因条）。 */
  readonly reason: string | null;
  readonly onDropItem: (item: ItemDragPayload | null) => void;
  /** 点击（按键由 useHotbarKeys 触发同一个函数）。 */
  readonly onPress: () => void;
  readonly onClear: () => void;
  readonly onHint: (text: string) => void;
}

function ReasonBar({ text }: { readonly text: string | null }): ReactElement | null {
  return text === null ? null : (
    <span className="hud-reason hud-reason--above" data-testid="hud-reason" role="status">
      {text}
    </span>
  );
}

function FreeCell({ keyName, reason, onDropItem, onHint }: HotbarCellProps): ReactElement {
  const drop = useItemDrop(onDropItem);
  const hint = th("loc.ui.hud.hotbar.free_reason", { key: keyName });
  return (
    <Slot id={skillCellId(keyName)}>
      <button
        type="button"
        className="hud-skill hud-skill--empty hud-skill--free"
        data-testid={`hotbar-free-${keyName.toLowerCase()}`}
        data-state="free"
        data-drop-over={drop.over ? true : undefined}
        aria-label={th("loc.ui.hud.hotbar.free", { key: keyName })}
        title={hint}
        onPointerDown={() => onHint(hint)}
        {...drop.handlers}
      >
        <span className="hud-skill__key" aria-hidden="true">
          {keyName}
        </span>
      </button>
      <ReasonBar text={reason} />
    </Slot>
  );
}

function ItemCell(props: HotbarCellProps & { readonly cell: HudHotbarCell }): ReactElement {
  const { keyName, cell, reason, onPress, onClear, onDropItem } = props;
  const drop = useItemDrop(onDropItem);
  const tip = (
    <>
      {cell.tip === undefined ? <span className="ui-tip__title">{cell.name}</span> : null}
      <span className="ui-tip__line">{th("loc.ui.hud.hotbar.tip_key", { key: keyName })}</span>
      <span className="ui-tip__line">{th("loc.ui.hud.hotbar.tip_count", { count: cell.count })}</span>
      <span className="ui-tip__line">{th("loc.ui.hud.hotbar.clear_hint")}</span>
    </>
  );
  return (
    <Slot id={skillCellId(keyName)}>
      <LazyItemHoverTip tip={cell.tip} extra={tip} suppressed={reason !== null}>
        <div
          className="hud-hotbar-cell"
          data-testid={`hotbar-cell-${keyName.toLowerCase()}`}
          data-empty={cell.count === 0 ? true : undefined}
          data-pending={cell.pending ? true : undefined}
          data-predicted={cell.cooldown?.predicted === true ? true : undefined}
          data-drop-over={drop.over ? true : undefined}
          onContextMenu={(e) => {
            e.preventDefault();
            onClear();
          }}
          {...drop.handlers}
        >
          <ItemSlot
            view="ready"
            item={{ name: cell.name, quality: null, ...(cell.cooldown === undefined ? {} : { cooldown: cell.cooldown }) }}
            {...(cell.iconId === undefined ? {} : { iconId: cell.iconId })}
            placeholder={{ category: "consumable", name: cell.name }}
            onPress={onPress}
          />
          <span className="hud-skill__key" aria-hidden="true">
            {keyName}
          </span>
          <span className="hud-hotbar-cell__count" data-testid={`hotbar-count-${keyName.toLowerCase()}`}>
            {th("loc.ui.hud.hotbar.count", { count: cell.count })}
          </span>
        </div>
      </LazyItemHoverTip>
      <ReasonBar text={reason} />
    </Slot>
  );
}

export function HotbarCell(props: HotbarCellProps): ReactElement {
  return props.cell === null ? <FreeCell {...props} /> : <ItemCell {...props} cell={props.cell} />;
}
