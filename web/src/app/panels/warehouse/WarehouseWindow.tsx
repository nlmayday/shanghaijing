// 仓库窗口外壳（P2 界面骨架，UI-WH-001 角色仓库、UI-WH-002 账号仓库，04_ux/02 §4.4、§3、§7；02_requirements/15 §7）。
// 左为仓库格（品类与搜索筛选、整理），右为背包格；点背包物品报告“存入”，点仓库物品报告“取出”。
// 只显示传进来的服务端视图，不在本地挪物品；存取命令与等待状态在 P2-C01 资产状态层落地后接入。
import { useRef, useState, type ReactElement, type ReactNode } from "react";
import { realmNodeLabel } from "../../../i18n/realm";
import { tw } from "../../../i18n/warehouse";
import { Button, ItemHoverTip, ItemSlot, Tabs, Window, type SlotItem, type WindowProps } from "../../../ui";
import type { ResourceId } from "../../../assets/manifest";
import { BAG_CATEGORIES, filterBag, isFiltering, isFull, NO_FILTER, type BagCapacity, type BagFilter } from "../bag/bag-model";
import { WINDOW_SIZE } from "../window-layout";
import { storeBlock, WAREHOUSE_SCREEN, type WarehouseClosedReason, type WarehouseItem, type WarehouseKind, type WarehouseView } from "./warehouse-model";
import { useWholeRows } from "./grid-fit";
import "./warehouse.css";

const SIZE = WINDOW_SIZE.warehouse;

export interface WarehouseWindowProps {
  readonly kind: WarehouseKind;
  readonly phase: "loading" | "ready" | "error" | "disabled";
  readonly warehouse: WarehouseView | null;
  readonly bag: WarehouseView | null;
  /** 服务端报告实例版本冲突（两端并发）：视图已按服务端刷新，这里只提示。 */
  readonly conflict: boolean;
  /** 进入战斗或离开 NPC 距离：页面按禁用状态显示原因（真正关闭由世界层接入）。 */
  readonly closedReason: WarehouseClosedReason | null;
  readonly errorText?: string;
  readonly disabledReason?: string;
  readonly onRetry?: () => void;
  readonly initial: WindowProps["initial"];
  readonly inline?: boolean;
  readonly onClose: () => void;
  readonly onStore: (instanceId: string) => void;
  readonly onTake: (instanceId: string) => void;
  readonly onSort: () => void;
  /** 整理按钮的状态（资产命令的等待与结果，P2-C05）；不给为可点。 */
  readonly sortState?: SortState;
  /** 最近一次存取被拒或失败的原因（服务端原因码对应的文案）；版本冲突走 conflict，不在这里。 */
  readonly errorNotice?: string;
  /** 标题栏下切换“角色仓库 / 账号仓库”标签页（两种都从仓库 NPC 打开，04_ux/02 §4.4）；调用方据此取对应视图。 */
  readonly onKindChange?: (kind: WarehouseKind) => void;
}

export type SortState = { readonly state: "idle" | "pending" | "success" } | { readonly state: "error"; readonly errorText: string } | { readonly state: "disabled"; readonly disabledReason: string };

const KINDS: readonly WarehouseKind[] = ["character", "account"];

export function WarehouseWindow(props: WarehouseWindowProps): ReactElement {
  const common = { title: tw("loc.ui.wh.title.window"), initial: props.initial, widthU: SIZE.w, heightU: SIZE.h, inline: props.inline ?? false, onClose: props.onClose } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.closedReason !== null) return <Window {...common} view="disabled" disabledReason={tw(`loc.ui.wh.closed.${props.closedReason}`)} />;
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading" || props.warehouse === null || props.bag === null) return <Window {...common} view="loading" />;
  return (
    <Window {...common} view="ready">
      <div className="wh-kinds" data-testid="wh-kind-tabs">
        <Tabs view="ready" tabs={KINDS.map((k) => ({ id: k, label: tw(`loc.ui.wh.title.${k}`) }))} activeId={props.kind} onChange={(id) => props.onKindChange?.(id as WarehouseKind)}>
          <WarehouseBody kind={props.kind} warehouse={props.warehouse} bag={props.bag} conflict={props.conflict} onStore={props.onStore} onTake={props.onTake} onSort={props.onSort} sortState={props.sortState} errorNotice={props.errorNotice} />
        </Tabs>
      </div>
    </Window>
  );
}

interface BodyProps {
  readonly kind: WarehouseKind;
  readonly warehouse: WarehouseView;
  readonly bag: WarehouseView;
  readonly conflict: boolean;
  readonly onStore: (instanceId: string) => void;
  readonly onTake: (instanceId: string) => void;
  readonly onSort: () => void;
  readonly sortState: SortState | undefined;
  readonly errorNotice: string | undefined;
}

function WarehouseBody(props: BodyProps): ReactElement {
  const firstEmpty = props.warehouse.items.length === 0;
  return (
    <div className="wh" data-screen={WAREHOUSE_SCREEN[props.kind]} data-wh-kind={props.kind} data-wh-state={firstEmpty ? "empty" : "ready"}>
      {props.conflict ? (
        <p className="wh__conflict" role="status" data-testid="wh-conflict">
          {tw("loc.ui.wh.conflict")}
        </p>
      ) : null}
      {props.errorNotice === undefined ? null : (
        <p className="wh__conflict" role="alert" data-testid="wh-error">
          {props.errorNotice}
        </p>
      )}
      {props.warehouse.capacity.total === 0 ? (
        // 服务端还没建这个仓库（容量 0、空 ID，P2-B04）：显示空状态，不画 0 个格子。
        <p className="wh__hint" data-testid="wh-unavailable">
          {tw("loc.ui.wh.unavailable")}
        </p>
      ) : (
        <WarehouseColumns {...props} />
      )}
    </div>
  );
}

function WarehouseColumns(props: BodyProps): ReactElement {
  return (
    <>
      <p className="wh__hint">{tw("loc.ui.wh.hint")}</p>
      <div className="wh__columns">
        <WarehouseSide kind={props.kind} view={props.warehouse} onTake={props.onTake} onSort={props.onSort} sortState={props.sortState} />
        <BagSide kind={props.kind} view={props.bag} onStore={props.onStore} />
      </div>
    </>
  );
}

interface CapacityProps {
  readonly capacity: BagCapacity;
  readonly testId?: string;
  /** 下一次免费扩容只对角色仓库与背包有意义（账号仓库只有基础与付费扩展）。 */
  readonly showExpand: boolean;
}

function Capacity({ capacity, testId, showExpand }: CapacityProps): ReactElement {
  const node = capacity.nextFreeExpandNode;
  return (
    <div className="wh__capacity" data-testid={testId} data-full={isFull(capacity) ? true : undefined}>
      <span className="wh__used">{tw("loc.ui.wh.capacity", { used: capacity.used, total: capacity.total })}</span>
      <span className="wh__sources">
        {capacity.sources.map((s) => (
          <span key={s.kind} className="wh__source" data-source={s.kind}>
            {tw(`loc.ui.wh.source.${s.kind}`, { slots: s.slots })}
          </span>
        ))}
      </span>
      {showExpand && node !== undefined ? <span className="wh__expand">{node === null ? tw("loc.ui.wh.next_expand_none") : tw("loc.ui.wh.next_expand", { node: realmNodeLabel(node) })}</span> : null}
    </div>
  );
}

interface WarehouseSideProps {
  readonly kind: WarehouseKind;
  readonly view: WarehouseView;
  readonly onTake: (instanceId: string) => void;
  readonly onSort: () => void;
  readonly sortState: SortState | undefined;
}

function WarehouseSide({ kind, view, onTake, onSort, sortState }: WarehouseSideProps): ReactElement {
  const [filter, setFilter] = useState<BagFilter>(NO_FILTER);
  const tabs = [{ id: "all", label: tw("loc.ui.wh.category.all") }, ...BAG_CATEGORIES.map((c) => ({ id: c, label: tw(`loc.ui.wh.category.${c}`) }))];
  return (
    <section className="wh__side" data-side="warehouse" aria-label={tw("loc.ui.wh.side.warehouse")}>
      <div className="wh__side-head">
        <h3 className="wh__side-title">{tw("loc.ui.wh.side.warehouse")}</h3>
        <input
          className="wh__search"
          type="search"
          aria-label={tw("loc.ui.wh.search")}
          placeholder={tw("loc.ui.wh.search")}
          title={tw("loc.ui.wh.search_hint")}
          value={filter.search}
          onChange={(e) => setFilter({ ...filter, search: e.target.value })}
        />
        <Button {...(sortState ?? { state: "idle" })} label={tw("loc.ui.wh.sort")} variant="secondary" onPress={onSort} />
      </div>
      <Capacity capacity={view.capacity} testId="wh-capacity" showExpand={kind === "character"} />
      <Tabs view="ready" tabs={tabs} activeId={filter.category} onChange={(id) => setFilter({ ...filter, category: id as BagFilter["category"] })}>
        <WarehouseGrid
          view={view}
          filter={filter}
          onClear={() => setFilter(NO_FILTER)}
          onTake={onTake}
          lead={
            view.items.length === 0 ? (
              <p className="wh__note" data-testid="wh-first-empty">
                {tw(`loc.ui.wh.first_empty.${kind}`)}
              </p>
            ) : null
          }
        />
      </Tabs>
    </section>
  );
}

function filterText(f: BagFilter): string {
  const category = tw(`loc.ui.wh.category.${f.category}`);
  const text = f.search.trim();
  return text === "" ? category : tw("loc.ui.wh.filter_search", { category, text });
}

interface WarehouseGridProps {
  readonly view: WarehouseView;
  readonly filter: BagFilter;
  readonly onClear: () => void;
  readonly onTake: (instanceId: string) => void;
  /** 格子区正上方的说明（首次空），与格子区一起贴底，中间不留空。 */
  readonly lead: ReactNode;
}

function WarehouseGrid({ view, filter, onClear, onTake, lead }: WarehouseGridProps): ReactElement {
  const filtering = isFiltering(filter);
  const shown = filterBag(view.items, filter);
  if (filtering && shown.length === 0) {
    return (
      <div className="wh__filter-empty" data-testid="wh-filter-empty">
        <span>{tw("loc.ui.wh.filter_empty", { filter: filterText(filter) })}</span>
        <Button label={tw("loc.ui.wh.clear_filter")} state="idle" variant="secondary" onPress={onClear} />
      </div>
    );
  }
  // 筛选中只列命中的物品；不筛选时补满空格，让格数等于总容量。
  const blanks = filtering ? 0 : Math.max(0, view.capacity.total - shown.length);
  return (
    <SlotGrid label={tw("loc.ui.wh.grid.warehouse")} testId="wh-grid-warehouse" blanks={blanks} lead={lead}>
      {shown.map((item) => (
        <ItemHoverTip key={item.instanceId} tip={item.tip}>
          <ItemSlot view="ready" item={slotItem(item)} {...iconProp(item)} placeholder={{ category: item.category, name: item.name }} onPress={() => onTake(item.instanceId)} />
        </ItemHoverTip>
      ))}
    </SlotGrid>
  );
}

interface BagSideProps {
  readonly kind: WarehouseKind;
  readonly view: WarehouseView;
  readonly onStore: (instanceId: string) => void;
}

function BagSide({ kind, view, onStore }: BagSideProps): ReactElement {
  const blocked = view.items.some((i) => storeBlock(kind, i) !== null);
  return (
    <section className="wh__side" data-side="bag" aria-label={tw("loc.ui.wh.side.bag")}>
      <div className="wh__side-head">
        <h3 className="wh__side-title">{tw("loc.ui.wh.side.bag")}</h3>
      </div>
      <Capacity capacity={view.capacity} showExpand={false} />
      {blocked ? (
        <p className="wh__note" data-testid="wh-bound-note">
          {tw("loc.ui.wh.bound_note", { reason: tw("loc.ui.wh.character_bound") })}
        </p>
      ) : null}
      <SlotGrid label={tw("loc.ui.wh.grid.bag")} testId="wh-grid-bag" blanks={Math.max(0, view.capacity.total - view.items.length)}>
        {view.items.map((item) => (
          <BagSlot key={item.instanceId} kind={kind} item={item} onStore={onStore} />
        ))}
      </SlotGrid>
    </section>
  );
}

function BagSlot(props: { readonly kind: WarehouseKind; readonly item: WarehouseItem; readonly onStore: (id: string) => void }): ReactElement {
  return (
    <ItemHoverTip tip={props.item.tip}>
      <BagSlotCell {...props} />
    </ItemHoverTip>
  );
}

function BagSlotCell({ kind, item, onStore }: { readonly kind: WarehouseKind; readonly item: WarehouseItem; readonly onStore: (id: string) => void }): ReactElement {
  if (storeBlock(kind, item) !== null) {
    return <ItemSlot view="disabled" item={slotItem(item)} {...iconProp(item)} placeholder={{ category: item.category, name: item.name }} disabledReason={tw("loc.ui.wh.character_bound")} />;
  }
  return <ItemSlot view="ready" item={slotItem(item)} {...iconProp(item)} placeholder={{ category: item.category, name: item.name }} onPress={() => onStore(item.instanceId)} />;
}

interface SlotGridProps {
  readonly label: string;
  readonly testId: string;
  readonly blanks: number;
  readonly children: ReactElement[];
  readonly lead?: ReactNode;
}

/** 格子区占满剩余高度、贴底，按整行定高（grid-fit.ts），左右两块底边对齐、最后一行不被切。 */
function SlotGrid({ label, testId, blanks, children, lead }: SlotGridProps): ReactElement {
  const box = useRef<HTMLDivElement>(null);
  const grid = useRef<HTMLDivElement>(null);
  const height = useWholeRows(box, grid);
  return (
    <div className="wh__grid-box" ref={box}>
      {lead}
      <div className="wh__grid" role="group" aria-label={label} data-testid={testId} ref={grid} style={height === null ? undefined : { height: `${height}px` }}>
        {children}
        {Array.from({ length: blanks }, (_, i) => (
          <ItemSlot key={`blank-${i}`} view="empty" />
        ))}
      </div>
    </div>
  );
}

const slotItem = (i: WarehouseItem): SlotItem => ({ name: i.name, quality: i.quality, count: i.count, bound: i.bound, locked: i.locked, pending: i.pending === true });
const iconProp = (i: WarehouseItem): { readonly iconId?: ResourceId } => (i.iconId === undefined ? {} : { iconId: i.iconId });
