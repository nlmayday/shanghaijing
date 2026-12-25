// 物品提示头部的图标（界面盘点 2026-12-25）：名称左边一枚 36 像素图标，金线凹槽框；没有图标不占位。
import type { ReactElement } from "react";
import type { ResourceId } from "../assets/manifest";
import { Icon } from "./Icon";

export function TipIcon({ id, label }: { readonly id: ResourceId | undefined; readonly label: string }): ReactElement | null {
  if (id === undefined) return null;
  return (
    <span className="ui-item-tip__icon" data-testid="item-tip-icon">
      <Icon id={id} label={label} />
    </span>
  );
}
