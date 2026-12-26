// 懒加载卡片的物品悬停提示（包体积，总指挥 2026-12-26）：HUD 快捷栏用。外壳与说明随 HUD 分包，
// 物品卡片（ItemTooltip、StackTooltip、ComparePanel 与物品提示文案表）单独成包；HUD 挂上后调 prefetchItemTipCard 预取，
// 预取完成后与静态版 ItemHoverTip 一样悬停即出。还没加载完时先出说明，卡片到了补上。
import { useEffect, useState, type ComponentType, type ReactElement, type ReactNode } from "react";
import { HoverTipShell, hasTipContent, tipContent } from "./hover-tip-shell";
import type { ItemTip } from "./ItemTipCard";

type Card = ComponentType<{ readonly tip: ItemTip }>;

let card: Card | null = null;
let loading: Promise<Card> | null = null;
const waiting = new Set<(c: Card) => void>();

/** 加载物品卡片（只加载一次）；完成后通知正在等的提示。 */
export function prefetchItemTipCard(): Promise<Card> {
  loading ??= import("./ItemTipCard").then((m) => {
    card = m.ItemTipCard;
    for (const fn of waiting) fn(m.ItemTipCard);
    waiting.clear();
    return m.ItemTipCard;
  });
  return loading;
}

function useCard(): Card | null {
  const [loaded, setLoaded] = useState<Card | null>(() => card);
  useEffect(() => {
    if (loaded !== null) return undefined;
    const done = (c: Card): void => setLoaded(() => c);
    waiting.add(done);
    void prefetchItemTipCard();
    return () => void waiting.delete(done);
  }, [loaded]);
  return loaded;
}

export interface LazyItemHoverTipProps {
  readonly tip: ItemTip | null | undefined;
  readonly extra?: ReactNode;
  readonly suppressed?: boolean;
  readonly children: ReactNode;
}

export function LazyItemHoverTip({ tip, extra, suppressed = false, children }: LazyItemHoverTipProps): ReactElement {
  const Loaded = useCard();
  return (
    <HoverTipShell hasContent={hasTipContent(tip, extra)} content={tipContent(tip, extra, (t) => (Loaded === null ? null : <Loaded tip={t} />))} suppressed={suppressed}>
      {children}
    </HoverTipShell>
  );
}
