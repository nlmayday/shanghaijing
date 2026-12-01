// 接到资产会话的仓库窗口（P2-C05）：两侧视图由资产状态层填充，存、取、整理走资产命令。
// 提交后等服务端结果才更新视图；版本冲突显示“物品状态已变化”并重新取容器视图（资产不变）；其他被拒显示服务端原因。
// 进战斗或离开 NPC 距离的关闭由世界层经 closedReason 给（P2-S04 之后接线）。
import { useCallback, useEffect, useMemo, useRef, type ReactElement } from "react";
import { AssetViewKind } from "../../../gen/shj/v1/asset_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { useAssetCommand, useAssetSnapshot, type AssetSession } from "../../../state/asset";
import { depositSpec, sortSpec, withdrawSpec } from "../../../state/asset/inventory-commands";
import { targetBusy, type AssetSnapshot, type CommandEntry } from "../../../state/asset/table";
import { containerOf } from "../../../state/asset/view";
import type { ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import type { BagCatalog } from "../bag/bag-assets";
import { WAREHOUSE_CONTAINER, warehouseViewsFromAssets } from "./warehouse-assets";
import { WarehouseWindow, type WarehouseWindowProps } from "./WarehouseWindow";

export type ConnectedWarehouseWindowProps = Omit<WarehouseWindowProps, "phase" | "warehouse" | "bag" | "conflict" | "onStore" | "onTake" | "onSort" | "sortState" | "errorNotice"> & {
  readonly session: AssetSession;
  readonly catalog: BagCatalog;
  /** 仓库 NPC 的实体 ID（命令带上，服务端做距离检查）。 */
  readonly npcEntityId: bigint;
};

const OWN_KEY = /^(wh-deposit|wh-withdraw|sort):/u;

/** 仓库相关、已有结果且没成功的命令（被拒、最终失败、可重试失败）。 */
function failuresOf(snapshot: AssetSnapshot): CommandEntry[] {
  return [...snapshot.commands.values()].filter((e) => OWN_KEY.test(e.key) && (e.phase === "rejected" || e.phase === "failed" || e.phase === "retryable"));
}

const isStale = (e: CommandEntry): boolean => e.errorCode === ErrorCode.ASSET_STALE_VERSION;

export function ConnectedWarehouseWindow({ session, catalog, npcEntityId, kind, ...rest }: ConnectedWarehouseWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const { assets } = snapshot;
  const views = warehouseViewsFromAssets(assets, kind, catalog, (id) => targetBusy(snapshot, id));
  const whKind = WAREHOUSE_CONTAINER[kind];
  const wh = containerOf(assets, whKind);
  const sort = useAssetCommand(
    session,
    useMemo(() => sortSpec(whKind, wh?.containerId ?? "", wh?.version ?? 0n), [whKind, wh?.containerId, wh?.version]),
  );

  const failures = failuresOf(snapshot);
  const stale = failures.filter(isStale);
  const other = failures.find((e) => !isStale(e));

  // 版本冲突：对每条冲突只重新取一次容器视图，视图到达前旧视图保留。
  const refreshed = useRef(new Set<string>());
  useEffect(() => {
    for (const e of stale) {
      if (refreshed.current.has(e.requestId)) continue;
      refreshed.current.add(e.requestId);
      session.requestView([AssetViewKind.CONTAINERS]);
    }
  }, [stale, session]);

  const act = useCallback(
    (id: string, from: ContainerKind, make: typeof depositSpec): void => {
      const entity = assets.items.get(id) ?? assets.stacks.get(id);
      if (entity === undefined) return;
      const amount = "amount" in entity ? entity.amount : 1n;
      failuresOf(session.get()).forEach((e) => session.dismiss(e.key));
      void session.submit(make(from, { itemId: id, amount, version: entity.version }, npcEntityId));
    },
    [assets, session, npcEntityId],
  );

  return (
    <WarehouseWindow
      {...rest}
      kind={kind}
      phase={views === null ? "loading" : "ready"}
      warehouse={views?.warehouse ?? null}
      bag={views?.bag ?? null}
      conflict={stale.length > 0}
      sortState={sort.button}
      {...(other === undefined ? {} : { errorNotice: lookupCopy(errorCopyKey(other.errorCode)) })}
      onStore={(id) => act(id, whKind, depositSpec)}
      onTake={(id) => act(id, whKind, withdrawSpec)}
      onSort={sort.submit}
    />
  );
}
