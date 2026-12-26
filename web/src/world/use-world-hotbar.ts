// 物品快捷栏接资产会话（P2-C17）：布局来自 HotbarStore，数量与冷却来自资产视图与冷却列表（服务端值）。
// 使用走现有的 ItemUse 资产命令（数量 1，带 request_id），结果与错误取自命令表。冷却以服务端为准：
// 按键后、服务端冷却（CooldownSync）回来之前，按物品的冷却时长（服务端视图 cooldown_ms）先显示本地预测（标为预测），
// 服务端冷却一到就改用它；使用被拒时预测清掉（总指挥 2026-12-26）。
import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { bagViewFromAssets, type ItemTips } from "../app/panels/bag/bag-items";
import { predictedCooldown, withCooldowns, type CooldownPrediction, type ItemCooldown } from "../app/panels/bag/bag-cooldown";
import type { BagItem } from "../app/panels/bag/bag-model";
import { cellKeyOf, withItemAt, withoutCell, type HotbarStore } from "../app/panels/hud/hotbar-layout";
import type { HotbarFailure, HudHotbar, HudHotbarCell } from "../app/panels/hud/hotbar-types";
import { lookupCopy, t } from "../i18n";
import { errorCopyKey } from "../i18n/errors";
import { targetBusy, type AssetSnapshot, type CommandEntry } from "../state/asset/table";
import { useSpec as consumeSpec } from "../state/asset/bag-commands";
import type { WorldAssets } from "./world-assets";
import { hotbarCells, stackToUse, updateLayout, type KnownItem } from "./hud-hotbar";

type Source = Pick<WorldAssets, "session" | "catalog" | "cooldownOf"> & Partial<Pick<WorldAssets, "subscribeIdentity">>;

/** 有物品在冷却时按这个间隔重绘（剩余秒数与遮罩）。 */
const COOLDOWN_TICK_MS = 200;
const USE_KEY = /^use:/u;
const noSubscribe = (): (() => void) => () => undefined;
const isFailure = (e: CommandEntry): boolean => e.phase === "rejected" || e.phase === "failed" || e.phase === "retryable";

/** 物品提示的生成不进世界包（世界包减重，2026-12-26）：进世界后懒加载，加载完格子才带提示；加载失败时只是没有提示。 */
function useItemTips(): ItemTips | null {
  const [tips, setTips] = useState<ItemTips | null>(null);
  useEffect(() => {
    let live = true;
    import("../app/panels/item-tip")
      .then((m) => {
        if (live) setTips({ instance: m.instanceTipOf, stack: m.stackTipOf });
      })
      // 分包加载失败（断网等）：格子照常显示名字与数量，只是悬停没有详细提示。
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, []);
  return tips;
}

function useTick(active: boolean): void {
  const [, setTick] = useState(0);
  useEffect(() => {
    if (!active) return undefined;
    const id = window.setInterval(() => setTick((n) => n + 1), COOLDOWN_TICK_MS);
    return () => window.clearInterval(id);
  }, [active]);
}

/** 背包里的消耗品；顺便记下名字与图标（数量变 0 后格子还要显示它）。 */
function bagItems(source: Source | null, snapshot: AssetSnapshot | null, known: Map<string, KnownItem>, cooldownOf: (group: string) => ItemCooldown | undefined, tips: ItemTips | null): readonly BagItem[] {
  if (source === null || snapshot === null) return [];
  const view = bagViewFromAssets(snapshot.assets, source.catalog, (id) => targetBusy(snapshot, id), tips ?? undefined);
  const items = withCooldowns(view?.items ?? [], cooldownOf);
  for (const i of items) if (i.category === "consumable" && i.templateId !== undefined && !i.unnamed) known.set(i.templateId, { name: i.name, iconId: i.iconId, cooldownGroup: i.cooldownGroup });
  return items;
}

const fallbackNameOf = (source: Source | null) => (templateId: string): string => {
  const key = `loc.item.${templateId}.name`;
  const name = source?.catalog.name(key) ?? key;
  return name === key ? t("loc.ui.item.unnamed_name") : name;
};

/** 失败的使用命令：它的堆叠属于快捷栏里哪一格（按模板对应）。 */
function failureKeyOf(store: HotbarStore, snapshot: AssetSnapshot, entry: CommandEntry): string | null {
  const templateId = snapshot.assets.stacks.get(entry.targetIds[0] ?? "")?.templateId;
  if (templateId === undefined) return null;
  for (const c of store.load().slots) {
    if (c.entry.kind === "item" && c.entry.itemTemplateId === templateId) return cellKeyOf(c.bar, c.slot);
  }
  return null;
}

export function useWorldHotbar(source: Source | null, store: HotbarStore | null): HudHotbar | undefined {
  const known = useRef(new Map<string, KnownItem>()).current;
  const tips = useItemTips();
  const session = source?.session ?? null;
  const snapshot = useSyncExternalStore(session?.subscribe ?? noSubscribe, () => session?.get() ?? null);
  const layout = useSyncExternalStore(store?.subscribe ?? noSubscribe, () => store?.load() ?? null);
  const [failure, setFailure] = useState<HotbarFailure | null>(null);
  const predictions = useRef(new Map<string, CooldownPrediction>()).current;
  const [, bump] = useState(0);
  const subscribeSelf = source?.subscribeIdentity;
  useEffect(() => (subscribeSelf === undefined ? undefined : subscribeSelf(() => bump((n) => n + 1))), [subscribeSelf]);
  const cooldownOf = (group: string): ItemCooldown | undefined => {
    const server = source?.cooldownOf(group);
    if (server !== undefined) predictions.delete(group);
    return predictedCooldown(server, predictions.get(group), performance.now());
  };
  const items = bagItems(source, snapshot, known, cooldownOf, tips);

  // 服务端拒绝或失败：原因交给那一格显示，并从命令表清掉（背包窗口开着时它自己的提示条照常处理自己的那份）。
  const commands = snapshot?.commands;
  useEffect(() => {
    if (session === null || store === null || snapshot === null || commands === undefined) return;
    for (const e of commands.values()) {
      if (!USE_KEY.test(e.key) || !isFailure(e)) continue;
      const group = snapshot.assets.stacks.get(e.targetIds[0] ?? "")?.cooldownGroup;
      if (group !== undefined) predictions.delete(group);
      const key = failureKeyOf(store, snapshot, e);
      if (key === null) continue;
      setFailure((prev) => ({ key, text: lookupCopy(errorCopyKey(e.errorCode)), n: (prev?.n ?? 0) + 1 }));
      session.dismiss(e.key);
    }
  }, [commands, session, store, snapshot, predictions]);

  // cooldownOf 每次渲染都是新的（读当前时刻），格子跟着每次渲染重算，冷却中由 useTick 驱动重绘。
  const cells: ReadonlyMap<string, HudHotbarCell> = layout === null ? new Map() : hotbarCells(layout, items, known, fallbackNameOf(source), cooldownOf);
  useTick([...cells.values()].some((c) => c.cooldown !== undefined));
  const latest = useRef({ items, snapshot, cells });
  latest.current = { items, snapshot, cells };
  const onUse = useCallback(
    (key: string): void => {
      const cell = latest.current.cells.get(key);
      const stackId = cell === undefined ? null : stackToUse(latest.current.items, cell.templateId);
      const stack = stackId === null ? undefined : latest.current.snapshot?.assets.stacks.get(stackId);
      if (session === null || stackId === null || stack === undefined) return;
      const outcome = session.submit(consumeSpec({ itemId: stackId, version: stack.version }, 1n));
      if (outcome === "blocked-offline") {
        setFailure((prev) => ({ key, kind: "offline", n: (prev?.n ?? 0) + 1 }));
        return;
      }
      if (outcome !== "sent") return;
      const used = latest.current.items.find((i) => i.instanceId === stackId);
      if (used?.cooldownGroup !== undefined && used.cooldownMs !== undefined) {
        predictions.set(used.cooldownGroup, { startedAtMs: performance.now(), totalMs: used.cooldownMs });
        bump((n) => n + 1);
      }
    },
    [session, predictions],
  );
  const onAssign = useCallback((key: string, item: { readonly templateId: string }): void => void (store !== null && updateLayout(store, (l) => withItemAt(l, key, item.templateId))), [store]);
  const onClear = useCallback((key: string): void => void (store !== null && updateLayout(store, (l) => withoutCell(l, key))), [store]);
  return store === null ? undefined : { cells, failure, onAssign, onClear, onUse };
}
