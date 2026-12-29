// 停靠的背包窗口（窗口规格 7）：仓库或商店打开时，背包作为另一扇窗口停在它右侧（间隔 8）、同高，各自可拖动。
// 保留分类筛选（总指挥 2026-12-16）；右键或双击把物品交给左边那扇窗口（存入、出售），拖动按左边窗口是否接受。
import { useState, type ReactElement, type ReactNode } from "react";
import { Window } from "../../../ui";
import { NO_FILTER, type BagFilter, type BagItem } from "../bag/bag-model";
import { DockGrid, type DockBagView } from "./dock-grid";
import { windowScale } from "../../../ui/window-scale";
import { BAG_GRID, DOCK, DOCK_GAP, dockedBagAt } from "./dock-size";
import "./dock.css";
import { Capacity, FilterToolbar } from "./dock-toolbar";

export interface DockedBagProps<T extends BagItem> {
  readonly title: string;
  readonly view: DockBagView<T>;
  /** 左边那扇窗口的位置与宽度：背包停在它右侧。 */
  readonly beside: { readonly x: number; readonly y: number; readonly w: number };
  readonly inline: boolean;
  /** 与左边那扇窗口同高（1280 下按技能栏上方的空间压低，总指挥 2026-12-28）。 */
  readonly heightU: number;
  readonly testId: string;
  readonly gridLabel: string;
  readonly movable: (item: T) => boolean;
  readonly disabledReason: string;
  readonly onMove: (instanceId: string) => void;
  readonly onReceive?: (instanceId: string) => void;
  /** 左键点选的多选（商店批量出售）。 */
  readonly picked?: ReadonlySet<string>;
  readonly onPick?: (instanceId: string) => void;
  /** 格子区上方的说明（例如账号仓库页“灰色的物品不能存入”）。 */
  readonly note?: ReactNode;
}

export function DockedBag<T extends BagItem>(props: DockedBagProps<T>): ReactElement | null {
  const [open, setOpen] = useState(true);
  const [filter, setFilter] = useState<BagFilter>(NO_FILTER);
  if (!open) return null;
  const at = props.inline ? { x: props.beside.x + props.beside.w + DOCK_GAP, y: props.beside.y } : dockedBagAt(props.beside, window.innerWidth, windowScale({ width: window.innerWidth }));
  const receive = props.onReceive === undefined ? {} : { onReceive: props.onReceive };
  const pick = props.onPick === undefined ? {} : { onPick: props.onPick, picked: props.picked ?? new Set<string>() };
  return (
    <Window title={props.title} view="ready" initial={at} widthU={DOCK.bagW} heightU={props.heightU} inline={props.inline} onClose={() => setOpen(false)}>
      <div className="dock__pane">
        <FilterToolbar capacity={<Capacity capacity={props.view.capacity} showExpand={false} />} filter={filter} onFilter={setFilter} searchable={false} />
        {props.note ?? null}
        <DockGrid side="bag" testId={props.testId} label={props.gridLabel} view={props.view} filter={filter} cols={BAG_GRID.cols} rows={BAG_GRID.rows} movable={props.movable} disabledReason={props.disabledReason} onMove={props.onMove} {...receive} {...pick} />
      </div>
    </Window>
  );
}
