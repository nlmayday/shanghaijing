// 停靠窗口对（仓库 + 背包、商店 + 背包）的格子区（窗口规格 5、7）：右键或双击把物品交给另一扇窗口，也可拖过去。
// 只报告意图，物品位置不在本地改动；不能移走的物品（如账号仓库页的角色绑定物）右键、双击、拖动都不发命令。
import { useState, type DragEvent, type ReactElement } from "react";
import { tw } from "../../../i18n/warehouse";
import { Button, ItemHoverTip, ItemSlot, SlotGrid, type SlotItem } from "../../../ui";
import type { ResourceId } from "../../../assets/manifest";
import { filterBag, isFiltering, type BagCapacity, type BagFilter, type BagItem } from "../bag/bag-model";

/** 一扇停靠窗口的格子视图：容量与物品都取服务端视图。 */
export interface DockBagView<T extends BagItem = BagItem> {
  readonly capacity: BagCapacity;
  readonly items: readonly T[];
}

/** 格子区属于哪一扇窗口：拖放只认从另一扇拖来的物品。 */
export type GridSide = "warehouse" | "bag";

/** 拖放载荷的类型：只认本窗口对拖出来的物品。 */
const DRAG_TYPE = "application/x-shj-dock-item";

export interface DockGridProps<T extends BagItem> {
  readonly side: GridSide;
  readonly testId: string;
  readonly label: string;
  readonly view: DockBagView<T>;
  readonly filter: BagFilter;
  readonly cols: number;
  readonly rows: number;
  /** 这件物品能不能从这一侧移走（账号仓库页的角色绑定物不能存入）。 */
  readonly movable: (item: T) => boolean;
  readonly disabledReason: string;
  /** 把这一侧的物品移到另一侧（存入或取出）。 */
  readonly onMove: (instanceId: string) => void;
  /** 从另一侧拖进来的物品；不给则这一侧不接受拖放。 */
  readonly onReceive?: (instanceId: string) => void;
  /** 筛选后一件都没有时显示“当前筛选”与清除按钮；不给则照常画空格子区。 */
  readonly onClear?: () => void;
  /** 左键点选的多选（商店批量出售）：已选的实例与点选回调；不给就不能点选。 */
  readonly picked?: ReadonlySet<string>;
  readonly onPick?: (instanceId: string) => void;
}

function readDrag(e: DragEvent<HTMLElement>): { readonly side: GridSide; readonly id: string } | null {
  const raw = e.dataTransfer.getData(DRAG_TYPE);
  const cut = raw.indexOf(":");
  if (cut <= 0) return null;
  const side = raw.slice(0, cut);
  return side === "warehouse" || side === "bag" ? { side, id: raw.slice(cut + 1) } : null;
}

export function DockGrid<T extends BagItem>(props: DockGridProps<T>): ReactElement {
  const { side, view, filter } = props;
  const [over, setOver] = useState(false);
  const filtering = isFiltering(filter);
  const shown = filterBag(view.items, filter);
  if (filtering && shown.length === 0 && props.onClear !== undefined) return <FilterEmpty filter={filter} onClear={props.onClear} />;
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
    if (drag !== null && drag.side !== side) props.onReceive?.(drag.id);
  };
  return (
    <div
      className="dock__grid"
      data-testid={props.testId}
      data-drop-over={over ? true : undefined}
      onDragStart={onDragStart}
      onDragOver={(e) => {
        e.preventDefault();
        setOver(true);
      }}
      onDragLeave={() => setOver(false)}
      onDrop={onDrop}
    >
      <SlotGrid cols={props.cols} rows={props.rows} label={props.label}>
        {shown.map((item) => (
          <GridSlot key={item.instanceId} item={item} movable={props.movable(item)} disabledReason={props.disabledReason} onMove={props.onMove} {...pickOf(props, item.instanceId)} />
        ))}
        {Array.from({ length: blanks }, (_, i) => (
          <ItemSlot key={`blank-${i}`} view="empty" />
        ))}
      </SlotGrid>
    </div>
  );
}

interface GridSlotProps {
  readonly item: BagItem;
  readonly movable: boolean;
  readonly disabledReason: string;
  readonly onMove: (instanceId: string) => void;
  /** 左键多选（商店批量出售）：给了才可点选，picked 为已选。 */
  readonly pick?: { readonly picked: boolean; readonly onPick: () => void };
}

const pickOf = <T extends BagItem>(props: DockGridProps<T>, id: string): Pick<GridSlotProps, "pick"> =>
  props.onPick === undefined ? {} : { pick: { picked: props.picked?.has(id) ?? false, onPick: () => props.onPick?.(id) } };

function GridSlot({ item, movable, disabledReason, onMove, pick }: GridSlotProps): ReactElement {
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
    <span className="dock__drag" draggable data-wh-item={item.instanceId}>
      <ItemHoverTip tip={item.tip}>
        <ItemSlot view="ready" {...look} onContextMenu={move} onDoubleClick={move} {...(pick === undefined ? {} : { picked: pick.picked, onPress: pick.onPick })} />
      </ItemHoverTip>
    </span>
  );
}

function FilterEmpty({ filter, onClear }: { readonly filter: BagFilter; readonly onClear: () => void }): ReactElement {
  return (
    <div className="dock__filter-empty" data-testid="wh-filter-empty">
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

const slotItem = (i: BagItem): SlotItem => ({ name: i.name, quality: i.quality, count: i.count, bound: i.bound, locked: i.locked, pending: i.pending === true });
const iconProp = (i: BagItem): { readonly iconId?: ResourceId } => (i.iconId === undefined ? {} : { iconId: i.iconId });
