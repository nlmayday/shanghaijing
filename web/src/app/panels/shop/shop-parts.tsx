// 商店三个标签页共用的小件：金额与剩余时间的文字、物品格、确认框的打开与按服务端结果关闭。
import { useEffect, useState, type ReactElement } from "react";
import { tsp } from "../../../i18n/shop";
import { ItemHoverTip, ItemSlot, type ConfirmDialogProps } from "../../../ui";
import type { ItemTip, QualityId } from "../../../ui";
import type { ResourceId } from "../../../assets/manifest";
import { remainingTime, type CurrencyId, type Remaining, type ShopSubmit } from "./shop-model";

/** “灵石 10”：数额是服务端给的整数，界面只拼文字。 */
export const money = (currency: CurrencyId, amount: bigint): string => tsp("loc.ui.shop.price", { currency: tsp(`loc.ui.shop.currency.${currency}`), amount });

/** 不足 1 小时只写分钟（“6 分钟”），否则“3 小时 20 分”。 */
export const durationText = (r: Remaining): string => (r.hours === 0 ? tsp("loc.ui.shop.duration_min", { minutes: r.minutes }) : tsp("loc.ui.shop.duration", { hours: r.hours, minutes: r.minutes }));

/** 剩余时间文字；已到期为 null。 */
export function remainingText(untilMs: number, nowMs: number): string | null {
  const r = remainingTime(untilMs, nowMs);
  return r === null ? null : durationText(r);
}

interface SlotLike {
  readonly name: string;
  readonly quality: QualityId;
  readonly count?: number;
  readonly bound?: boolean;
  readonly locked?: boolean;
  readonly iconId?: ResourceId;
  readonly tip?: ItemTip;
}

/** 列表行里的物品格（只显示，按下交给 onPress）。 */
export function ShopSlot({ item, onPress }: { readonly item: SlotLike; readonly onPress?: () => void }): ReactElement {
  const slot = { name: item.name, quality: item.quality, count: item.count ?? 1, bound: item.bound ?? false, locked: item.locked ?? false };
  return (
    <ItemHoverTip tip={item.tip}>
      <ItemSlot view="ready" item={slot} {...(item.iconId === undefined ? {} : { iconId: item.iconId })} placeholder={{ name: item.name }} {...(onPress === undefined ? {} : { onPress })} />
    </ItemHoverTip>
  );
}

type DialogState = Pick<ConfirmDialogProps, "state"> & ({ readonly state: "idle" | "pending" | "querying" } | { readonly state: "error"; readonly errorText: string });

/** 确认框按当前命令状态显示：success 表示上一笔已结束，新开的确认框从 idle 开始。 */
export function dialogState(submit: ShopSubmit): DialogState {
  if (submit.state === "error") return { state: "error", errorText: submit.errorText };
  return { state: submit.state === "success" ? "idle" : submit.state };
}

/** 确认框的目标：服务端回 SUCCESS 时关闭（不在本地先显示成功）。 */
export function useConfirmTarget<T>(submit: ShopSubmit): readonly [T | null, (next: T | null) => void] {
  const [target, setTarget] = useState<T | null>(null);
  useEffect(() => {
    if (submit.state === "success") setTarget(null);
  }, [submit.state]);
  return [target, setTarget];
}
