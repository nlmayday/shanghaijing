// 接到资产会话的背包窗口（P2-C01 接线、P2-C03 奖励暂存）：背包视图由资产状态层填充；快照到达前显示加载中。
// 奖励暂存区取自资产视图的暂存条目，领取走资产命令。背包内的移动、合并、拆分、整理、锁定、使用、丢弃走 bag-ops-connect。
// “新获得”由客户端本地判定（总指挥 2026-12-02）：第一份背包是基准，之后新进来的标新，悬停或打开对应品类页签后清除。
import { useEffect, useRef, useState, type ReactElement } from "react";
import { useAssetSnapshot, type AssetSession } from "../../../state/asset";
import { targetBusy } from "../../../state/asset/table";
import { ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import type { ItemCompare } from "../../../state/asset/compare";
import { containerOf, type AssetState } from "../../../state/asset/view";
import { statLabel } from "../item-tip";
import { bagViewFromAssets, ITEM_TIPS, type BagCatalog, type ItemTips } from "./bag-assets";
import { withServerCompare } from "./bag-compare";
import { withCooldowns, type ItemCooldown } from "./bag-cooldown";
import type { BagCategory, BagView } from "./bag-model";
import { stagingViewFromAssets } from "./bag-staging";
import { BagWindow, type BagWindowProps } from "./BagWindow";
import { createNewItemTracker, type NewItemEntry, type NewItemMark, type NewItemTracker } from "./new-items";
import { RewardStaging } from "./RewardStaging";
import { useBagOps } from "./bag-ops-connect";

export type ConnectedBagWindowProps = Omit<BagWindowProps, "phase" | "bag" | "staging" | "ops" | "onItemSeen" | "onCategorySeen" | "onItemHover"> & {
  /** 服务端物品对比（P2-C04）：悬停装备时请求，提示里的对比取它的回复；不给时提示照旧（无服务端对比）。 */
  readonly compare?: ItemCompare | undefined;
  readonly session: AssetSession;
  readonly catalog: BagCatalog;
  /** 物品冷却组的剩余冷却（药品共享冷却）；不给时不显示冷却。 */
  readonly cooldownOf?: (group: string) => ItemCooldown | undefined;
  /** “新获得”的本机记录（按角色，P2-S07i）；不给时没有记录，以第一次看到的背包为基准。 */
  readonly newMark?: NewItemMark | undefined;
};

/** 背包货币栏显示的币种：灵石（currencies.yaml 的 spirit_stone，P2 只有这一种常用币）。 */
const LINGSHI_ID = "spirit_stone";

/** 冷却显示的刷新间隔：有物品在冷却时按快档重绘（剩余秒数与遮罩）；有带冷却组的物品但都不在冷却时按慢档检查
 * （冷却同步可能晚于物品视图到达）；都没有就不刷新。 */
const COOLDOWN_TICK_MS = { cooling: 200, watching: 1000 } as const;

function useCooldownTick(mode: "cooling" | "watching" | null): void {
  const [, setTick] = useState(0);
  useEffect(() => {
    if (mode === null) return undefined;
    const id = window.setInterval(() => setTick((n) => n + 1), COOLDOWN_TICK_MS[mode]);
    return () => window.clearInterval(id);
  }, [mode]);
}

/** 背包物品交给“新获得”记录（实例带服务端获得时间，堆叠不带）；标记变化时重绘；关窗时存回见过的最晚获得时间。 */
function useNewItems(bag: BagView | null, assets: AssetState, newMark: NewItemMark | undefined): { readonly tracker: NewItemTracker; readonly refresh: () => void } {
  const tracker = useRef<NewItemTracker | null>(null);
  tracker.current ??= createNewItemTracker(newMark?.load() ?? null);
  const t = tracker.current;
  const [, setVersion] = useState(0);
  const refresh = (): void => setVersion(t.version());
  const key = bag === null ? null : bag.items.map((i) => `${i.instanceId}:${String(assets.items.get(i.instanceId)?.acquiredAtUnixMs ?? "s")}`).join("|");
  useEffect(() => {
    if (key === null) return;
    const entries = key === "" ? [] : key.split("|").map(entryOf);
    t.observe(entries);
    setVersion(t.version());
  }, [key, t]);
  useEffect(() => () => newMark?.save(t.mark()), [newMark, t]);
  return { tracker: t, refresh };
}

/** “实例 ID:获得时间”或“堆叠 ID:s”还原成记录项。 */
function entryOf(part: string): NewItemEntry {
  const cut = part.lastIndexOf(":");
  const stamp = part.slice(cut + 1);
  return { id: part.slice(0, cut), acquiredAtMs: stamp === "s" ? null : Number(stamp) };
}

/** 悬停装备时向服务端取对比：同一件在已穿装备没变时只取一次（已穿容器版本变了重新取）；回复到达时重绘。 */
function useServerCompare(compare: ItemCompare | undefined, equippedVersion: string): { readonly tips: ItemTips; readonly onHover: ((id: string) => void) | undefined } {
  const [, setTick] = useState(0);
  const asked = useRef(new Map<string, string>());
  useEffect(() => compare?.subscribe(() => setTick((n) => n + 1)), [compare]);
  if (compare === undefined) return { tips: ITEM_TIPS, onHover: undefined };
  const tips: ItemTips = { ...ITEM_TIPS, instance: (i, name) => withServerCompare(ITEM_TIPS.instance(i, name), compare.get(i.instanceId), i.slotId, statLabel) };
  const onHover = (id: string): void => {
    if (asked.current.get(id) === equippedVersion) return;
    asked.current.set(id, equippedVersion);
    compare.request(id);
  };
  return { tips, onHover };
}

export function ConnectedBagWindow({ session, catalog, cooldownOf, compare, newMark, ...rest }: ConnectedBagWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const equipped = containerOf(snapshot.assets, ContainerKind.EQUIPPED);
  const server = useServerCompare(compare, `${equipped?.containerId ?? ""}:${equipped?.version ?? 0n}`);
  const raw = bagViewFromAssets(snapshot.assets, catalog, (id) => targetBusy(snapshot, id), server.tips);
  const base = raw === null || cooldownOf === undefined ? raw : { ...raw, items: withCooldowns(raw.items, cooldownOf) };
  const items = base?.items ?? [];
  useCooldownTick(items.some((i) => i.cooldown !== undefined) ? "cooling" : items.some((i) => i.cooldownGroup !== undefined) ? "watching" : null);
  const ops = useBagOps(session);
  const { tracker, refresh } = useNewItems(base, snapshot.assets, newMark);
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
  const lingshi = snapshot.assets.wallets.get(LINGSHI_ID)?.balance;
  return <BagWindow {...rest} {...(lingshi === undefined ? {} : { lingshi })} phase={bag === null ? "loading" : "ready"} bag={bag} staging={staging} ops={ops} onItemSeen={onItemSeen} onCategorySeen={onCategorySeen} onItemHover={server.onHover} />;
}
