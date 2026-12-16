// 仓库与停靠背包的格子区（窗口规格 5、7）：右键或双击存取，也可把物品拖到另一扇窗口的格子区。
// 只报告意图，物品位置不在本地改动；角色绑定物在账号仓库页不可存入，右键、双击、拖动都不发命令。
import { useState, type DragEvent, type ReactElement } from "react";
import { tw } from "../../../i18n/warehouse";
import { Button, ItemHoverTip, ItemSlot, SlotGrid, type SlotItem } from "../../../ui";
import type { ResourceId } from "../../../assets/manifest";
import { filterBag, isFiltering, type BagFilter } from "../bag/bag-model";
import type { WarehouseItem, WarehouseView } from "./warehouse-model";

export type GridSide = "warehouse" | "bag";

/** 拖放载荷的类型：只认本窗口对拖出来的物品。 */
const DRAG_TYPE = "application/x-shj-wh-item";

export interface WarehouseGridProps {
  readonly side: GridSide;
  readonly view: WarehouseView;
  readonly filter: BagFilter;
  readonly cols: number;
  readonly rows: number;
  /** 这件物品能不能从这一侧移走（账号仓库页的角色绑定物不能存入）。 */
  readonly movable: (item: WarehouseItem) => boolean;
  readonly disabledReason: string;
  /** 把这一侧的物品移到另一侧（存入或取出）。 */
  readonly onMove: (instanceId: string) => void;
  /** 从另一侧拖进来的物品。 */
  readonly onReceive: (instanceId: string) => void;
  readonly onClear: () => void;
}

function readDrag(e: DragEvent<HTMLElement>): { readonly side: GridSide; readonly id: string } | null {
  const raw = e.dataTransfer.getData(DRAG_TYPE);
  const cut = raw.indexOf(":");
  if (cut <= 0) return null;
  const side = raw.slice(0, cut);
  return side === "warehouse" || side === "bag" ? { side, id: raw.slice(cut + 1) } : null;
}

export function WarehouseGrid(props: WarehouseGridProps): ReactElement {
  const { side, view, filter } = props;
  const [over, setOver] = useState(false);
  const filtering = isFiltering(filter);
  const shown = filterBag(view.items, filter);
  if (filtering && shown.length === 0 && side === "warehouse") return <FilterEmpty filter={filter} onClear={props.onClear} />;
  const blanks = filtering ? 0 : Math.max(0, view.capacity.total - shown.length);
  const onDragStart = (e: DragEvent<HTMLDivElement>): void => {
    const id = (e.target as HTMLElement).closest<HTMLElement>("[data-wh-item]")?.dataset["whItem"];
    if (id === undefined) return;
    e.dataTransfer.setData(DRAG_TYPE, `${side}:${id}`);
    e.dataTransfer.effectAllowed = "move";
  };
  const onDrop = (e: DragEvent<HTMLDivElement>): void => {
    e.preventDefault();
    setOver(false);
    const drag = readDrag(e);
    if (drag !== null && drag.side !== side) props.onReceive(drag.id);
  };
  return (
    <div
      className="wh__grid"
      data-testid={`wh-grid-${side}`}
      data-drop-over={over ? true : undefined}
      onDragStart={onDragStart}
      onDragOver={(e) => {
        e.preventDefault();
        setOver(true);
      }}
      onDragLeave={() => setOver(false)}
      onDrop={onDrop}
    >
      <SlotGrid cols={props.cols} rows={props.rows} label={tw(`loc.ui.wh.grid.${side}`)}>
        {shown.map((item) => (
          <GridSlot key={item.instanceId} item={item} movable={props.movable(item)} disabledReason={props.disabledReason} onMove={props.onMove} />
        ))}
        {Array.from({ length: blanks }, (_, i) => (
          <ItemSlot key={`blank-${i}`} view="empty" />
        ))}
      </SlotGrid>
    </div>
  );
}

interface GridSlotProps {
  readonly item: WarehouseItem;
  readonly movable: boolean;
  readonly disabledReason: string;
  readonly onMove: (instanceId: string) => void;
}

function GridSlot({ item, movable, disabledReason, onMove }: GridSlotProps): ReactElement {
  const look = { item: slotItem(item), ...iconProp(item), placeholder: { category: item.category, name: item.name } } as const;
  if (!movable) {
    return (
      <ItemHoverTip tip={item.tip}>
        <ItemSlot view="disabled" {...look} disabledReason={disabledReason} />
      </ItemHoverTip>
    );
  }
  // 待处理的物品（命令等结果中）照常显示，不能再存取。
  if (item.pending === true) {
    return (
      <ItemHoverTip tip={item.tip}>
        <ItemSlot view="ready" {...look} />
      </ItemHoverTip>
    );
  }
  const move = (): void => onMove(item.instanceId);
  return (
    <span className="wh__drag" draggable data-wh-item={item.instanceId}>
      <ItemHoverTip tip={item.tip}>
        <ItemSlot view="ready" {...look} onContextMenu={move} onDoubleClick={move} />
      </ItemHoverTip>
    </span>
  );
}

function FilterEmpty({ filter, onClear }: { readonly filter: BagFilter; readonly onClear: () => void }): ReactElement {
  return (
    <div className="wh__filter-empty" data-testid="wh-filter-empty">
      <span>{tw("loc.ui.wh.filter_empty", { filter: filterText(filter) })}</span>
      <Button label={tw("loc.ui.wh.clear_filter")} state="idle" variant="secondary" onPress={onClear} />
    </div>
  );
}

function filterText(f: BagFilter): string {
  const category = tw(`loc.ui.wh.category.${f.category}`);
  const text = f.search.trim();
  return text === "" ? category : tw("loc.ui.wh.filter_search", { category, text });
}

const slotItem = (i: WarehouseItem): SlotItem => ({ name: i.name, quality: i.quality, count: i.count, bound: i.bound, locked: i.locked, pending: i.pending === true });
const iconProp = (i: WarehouseItem): { readonly iconId?: ResourceId } => (i.iconId === undefined ? {} : { iconId: i.iconId });
