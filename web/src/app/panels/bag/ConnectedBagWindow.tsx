// 接到资产会话的背包窗口（P2-C01 接线、P2-C03 奖励暂存）：背包视图由资产状态层填充；快照到达前显示加载中。
// 奖励暂存区取自资产视图的暂存条目，领取走资产命令。背包内的移动、合并、拆分、整理、锁定、使用、丢弃走 bag-ops-connect。
// “新获得”由客户端本地判定（总指挥 2026-12-02）：第一份背包是基准，之后新进来的标新，悬停或打开对应品类页签后清除。
import { useEffect, useRef, useState, type ReactElement } from "react";
import { useAssetSnapshot, type AssetSession } from "../../../state/asset";
import { targetBusy } from "../../../state/asset/table";
import { bagViewFromAssets, type BagCatalog } from "./bag-assets";
import type { BagCategory, BagView } from "./bag-model";
import { stagingViewFromAssets } from "./bag-staging";
import { BagWindow, type BagWindowProps } from "./BagWindow";
import { createNewItemTracker, type NewItemTracker } from "./new-items";
import { RewardStaging } from "./RewardStaging";
import { useBagOps } from "./bag-ops-connect";

export type ConnectedBagWindowProps = Omit<BagWindowProps, "phase" | "bag" | "staging" | "ops" | "onItemSeen" | "onCategorySeen"> & {
  readonly session: AssetSession;
  readonly catalog: BagCatalog;
};

/** 背包里的实例 ID 交给“新获得”记录；标记变化时重绘。 */
function useNewItems(bag: BagView | null): { readonly tracker: NewItemTracker; readonly refresh: () => void } {
  const tracker = useRef<NewItemTracker>(createNewItemTracker()).current;
  const [, setVersion] = useState(0);
  const refresh = (): void => setVersion(tracker.version());
  const ids = bag === null ? null : bag.items.map((i) => i.instanceId).join("|");
  useEffect(() => {
    if (ids === null) return;
    tracker.observe(ids === "" ? [] : ids.split("|"));
    setVersion(tracker.version());
  }, [ids, tracker]);
  return { tracker, refresh };
}

export function ConnectedBagWindow({ session, catalog, ...rest }: ConnectedBagWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const base = bagViewFromAssets(snapshot.assets, catalog, (id) => targetBusy(snapshot, id));
  const ops = useBagOps(session);
  const { tracker, refresh } = useNewItems(base);
  const bag = base === null ? null : { ...base, items: base.items.map((i) => (tracker.isNew(i.instanceId) ? { ...i, isNew: true } : i)) };
  const staged = stagingViewFromAssets(snapshot.assets, catalog);
  const bagFull = bag !== null && bag.capacity.used >= bag.capacity.total;
  const staging = staged === null ? undefined : <RewardStaging session={session} view={staged} bagFull={bagFull} />;
  const onItemSeen = (id: string): void => {
    tracker.seen(id);
    refresh();
  };
  const onCategorySeen = (category: BagCategory): void => {
    tracker.seenAll((base?.items ?? []).filter((i) => i.category === category).map((i) => i.instanceId));
    refresh();
  };
  return <BagWindow {...rest} phase={bag === null ? "loading" : "ready"} bag={bag} staging={staging} ops={ops} onItemSeen={onItemSeen} onCategorySeen={onCategorySeen} />;
}
