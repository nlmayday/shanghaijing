// 仓库窗口（UI-WH-001 角色仓库、UI-WH-002 账号仓库，04_ux/02 §4.4、§3、§7；02_requirements/15 §7）。
// 窗口规格 7：仓库是独立窗口，背包作为另一扇窗口停靠在它右侧（间隔 8），两扇各自可拖动；关仓库时停靠的背包一起关。
// 右键或双击背包物品存入、仓库物品取出，也可拖到另一扇窗口。只显示服务端视图，不在本地挪物品。
import { useState, type ReactElement } from "react";
import { tw } from "../../../i18n/warehouse";
import { IconButton, rememberedPosition, Tabs, Window, type WindowProps } from "../../../ui";
import { NO_FILTER, type BagFilter } from "../bag/bag-model";
import { DockedBag } from "../dock/DockedBag";
import { DockGrid } from "../dock/dock-grid";
import { DOCK, WH_GRID } from "../dock/dock-size";
import { Capacity, FilterToolbar } from "../dock/dock-toolbar";
import "../dock/dock.css";
import { storeBlock, WAREHOUSE_SCREEN, type WarehouseClosedReason, type WarehouseItem, type WarehouseKind, type WarehouseView } from "./warehouse-model";
import "./warehouse.css";
import { liveWindowHeight } from "../window-layout";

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
  /** 切换“角色仓库 / 账号仓库”小页签（两种都从仓库 NPC 打开，04_ux/02 §4.4）；调用方据此取对应视图。 */
  readonly onKindChange?: (kind: WarehouseKind) => void;
}

export type SortState = { readonly state: "idle" | "pending" | "success" } | { readonly state: "error"; readonly errorText: string } | { readonly state: "disabled"; readonly disabledReason: string };

const KINDS: readonly WarehouseKind[] = ["character", "account"];
/** 仓库窗口记住拖动后的位置；停靠的背包跟着它的位置摆。 */
const MEMORY_KEY = "warehouse";

export function WarehouseWindow(props: WarehouseWindowProps): ReactElement {
  const common = {
    title: tw("loc.ui.wh.title.window"),
    help: tw("loc.ui.wh.hint"),
    initial: props.initial,
    memoryKey: MEMORY_KEY,
    widthU: DOCK.warehouseW,
    heightU: liveWindowHeight("warehouse", props.inline ?? false),
    inline: props.inline ?? false,
    onClose: props.onClose,
  } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.closedReason !== null) return <Window {...common} view="disabled" disabledReason={tw(`loc.ui.wh.closed.${props.closedReason}`)} />;
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading" || props.warehouse === null || props.bag === null) return <Window {...common} view="loading" />;
  return <ReadyWindows {...props} common={common} warehouse={props.warehouse} bag={props.bag} />;
}

type Common = Omit<WindowProps, "view"> & { readonly title: string };

interface ReadyProps extends WarehouseWindowProps {
  readonly common: Common;
  readonly warehouse: WarehouseView;
  readonly bag: WarehouseView;
}

function ReadyWindows(props: ReadyProps): ReactElement {
  const at = rememberedPosition(MEMORY_KEY) ?? props.initial;
  const canStore = (i: WarehouseItem): boolean => storeBlock(props.kind, i) === null;
  const blocked = props.bag.items.some((i) => !canStore(i));
  const note = blocked ? (
    <p className="wh__note" data-testid="wh-bound-note">
      {tw("loc.ui.wh.bound_note", { reason: tw("loc.ui.wh.character_bound") })}
    </p>
  ) : null;
  return (
    <>
      <Window {...props.common} view="ready">
        <div className="wh" data-screen={WAREHOUSE_SCREEN[props.kind]} data-wh-kind={props.kind} data-wh-state={props.warehouse.items.length === 0 ? "empty" : "ready"}>
          <div className="wh__kinds" data-testid="wh-kind-tabs">
            <Tabs view="ready" variant="window" tabs={KINDS.map((k) => ({ id: k, label: tw(`loc.ui.wh.title.${k}`) }))} activeId={props.kind} onChange={(id) => props.onKindChange?.(id as WarehouseKind)}>
              <WarehousePane {...props} />
            </Tabs>
          </div>
        </div>
      </Window>
      <DockedBag
        title={tw("loc.ui.wh.side.bag")}
        view={props.bag}
        beside={{ ...at, w: DOCK.warehouseW }}
        heightU={liveWindowHeight("warehouse", props.common.inline ?? false)}
        inline={props.common.inline ?? false}
        testId="wh-grid-bag"
        gridLabel={tw("loc.ui.wh.grid.bag")}
        movable={canStore}
        disabledReason={tw("loc.ui.wh.character_bound")}
        onMove={props.onStore}
        onReceive={props.onTake}
        note={note}
      />
    </>
  );
}

function Notices({ conflict, errorNotice, sortState }: { readonly conflict: boolean; readonly errorNotice: string | undefined; readonly sortState: SortState | undefined }): ReactElement {
  return (
    <>
      {conflict ? (
        <p className="wh__notice" role="status" data-testid="wh-conflict">
          {tw("loc.ui.wh.conflict")}
        </p>
      ) : null}
      {errorNotice === undefined ? null : (
        <p className="wh__notice" role="alert" data-testid="wh-error">
          {errorNotice}
        </p>
      )}
      {sortState?.state === "error" ? (
        <p className="wh__notice" role="alert">
          {sortState.errorText}
        </p>
      ) : null}
    </>
  );
}

function WarehousePane(props: ReadyProps): ReactElement {
  const [filter, setFilter] = useState<BagFilter>(NO_FILTER);
  const { warehouse } = props;
  if (warehouse.capacity.total === 0) {
    // 服务端还没建这个仓库（容量 0、空 ID，P2-B04）：显示空状态，不画 0 个格子。
    return (
      <p className="wh__note" data-testid="wh-unavailable">
        {tw("loc.ui.wh.unavailable")}
      </p>
    );
  }
  const sortBusy = props.sortState?.state === "pending" || props.sortState?.state === "disabled";
  return (
    <div className="wh__pane">
      <FilterToolbar capacity={<Capacity capacity={warehouse.capacity} testId="wh-capacity" showExpand={props.kind === "character"} />} filter={filter} onFilter={setFilter} searchable>
        <IconButton icon="sort" label={tw("loc.ui.wh.sort")} onPress={props.onSort} disabled={sortBusy} />
      </FilterToolbar>
      <Notices conflict={props.conflict} errorNotice={props.errorNotice} sortState={props.sortState} />
      {warehouse.items.length === 0 ? (
        <p className="wh__note" data-testid="wh-first-empty">
          {tw(`loc.ui.wh.first_empty.${props.kind}`)}
        </p>
      ) : null}
      <DockGrid side="warehouse" testId="wh-grid-warehouse" label={tw("loc.ui.wh.grid.warehouse")} view={warehouse} filter={filter} cols={WH_GRID.cols} rows={WH_GRID.rows} movable={() => true} disabledReason="" onMove={props.onTake} onReceive={props.onStore} onClear={() => setFilter(NO_FILTER)} />
    </div>
  );
}
