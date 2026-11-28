import type { ReactElement, ReactNode } from "react";
import { t } from "../i18n";
import { cssVars } from "./css-vars";
import type { QualityId } from "./types";
import "./shared.css";
import "./item-slot.css";

export interface SlotItem {
  readonly name: string;
  readonly quality: QualityId;
  readonly count?: number;
  readonly bound?: boolean;
  readonly locked?: boolean;
}

interface SlotBase {
  readonly icon?: ReactNode;
  readonly onPress?: () => void;
}

export type ItemSlotProps = SlotBase &
  (
    | { readonly view: "loading" | "empty" }
    | { readonly view: "ready"; readonly item: SlotItem }
    | { readonly view: "error"; readonly errorText?: string }
    | { readonly view: "disabled"; readonly disabledReason: string; readonly item?: SlotItem }
  );

const qualityLabel = (q: QualityId): string => t(`loc.ui.quality.${q}`);

function describe(props: ItemSlotProps): string {
  switch (props.view) {
    case "loading":
      return t("loc.ui.common.loading");
    case "empty":
      return t("loc.ui.item.empty_slot");
    case "error":
      return props.errorText ?? t("loc.ui.item.load_failed");
    case "disabled":
      return props.disabledReason;
    case "ready": {
      const { item } = props;
      const parts = [item.name, qualityLabel(item.quality)];
      if (item.bound) parts.push(t("loc.ui.item.bound_badge"));
      if (item.locked) parts.push(t("loc.ui.item.locked"));
      return parts.join(" ");
    }
  }
}

// 物品格：品阶同时用颜色、边框纹样与形状标识（04_ux/02 §10），绑定与锁定用角标。
export function ItemSlot(props: ItemSlotProps): ReactElement {
  const item = props.view === "ready" || props.view === "disabled" ? props.item : undefined;
  const style = item
    ? cssVars({
        "--slot-color": `var(--q-${item.quality})`,
        "--slot-border": `var(--q-${item.quality}-border)`,
      })
    : undefined;
  const label = describe(props);
  return (
    <button
      type="button"
      className="ui-slot"
      data-state={props.view}
      data-quality={item?.quality}
      style={style}
      aria-label={label}
      aria-busy={props.view === "loading"}
      aria-disabled={props.view === "disabled" || props.view === "loading"}
      title={props.view === "disabled" ? props.disabledReason : undefined}
      onClick={props.view === "ready" ? props.onPress : undefined}
    >
      {props.icon ? <span className="ui-slot__icon">{props.icon}</span> : null}
      {item ? (
        <span
          className="ui-slot__mark"
          data-mark="quality"
          style={cssVars({ "--mark-shape": `var(--q-${item.quality}-mark)` })}
          aria-hidden="true"
        />
      ) : null}
      {item?.count !== undefined && item.count > 1 ? <span className="ui-slot__count">{item.count}</span> : null}
      {item?.bound ? (
        <span className="ui-slot__badge" data-badge="bound" aria-hidden="true">
          {t("loc.ui.item.bound_badge")}
        </span>
      ) : null}
      {item?.locked ? <span className="ui-slot__lock" data-badge="locked" aria-hidden="true" /> : null}
      {props.view === "error" ? <span className="ui-slot__error" aria-hidden="true" /> : null}
    </button>
  );
}
