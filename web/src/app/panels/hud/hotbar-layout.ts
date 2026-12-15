// 快捷栏布局（P2-C17）。形状与服务端设置里的快捷栏一致（B16 随账号设置下发，上线前存本地）：
// 整份布局替换式写入（只列有内容的格，没列的格即为清空），带期望版本，版本过期被拒绝。
// 排数与每排格数读布局自己的字段；第 0 排对应 1–0 键，第 1 排对应 Q–P 键。
import { ROW1_KEYS, ROW2_KEYS } from "./hud-layout";

export type HotbarEntry = { readonly kind: "skill"; readonly skillId: string } | { readonly kind: "item"; readonly itemTemplateId: string };

/** bar、slot 都从 0 起。 */
export interface HotbarCell {
  readonly bar: number;
  readonly slot: number;
  readonly entry: HotbarEntry;
}

export interface HotbarLayout {
  /** 服务端版本，从 0 起；每次保存成功加一。 */
  readonly version: number;
  readonly barCount: number;
  readonly slotsPerBar: number;
  readonly slots: readonly HotbarCell[];
}

/** 本地默认值：服务端设置给了就以服务端为准。 */
const DEFAULT_BAR_COUNT = 2;
const DEFAULT_SLOTS_PER_BAR = 10;

/** 每排的键名（与技能栏格子上显示的键一致）。 */
const BAR_KEYS: readonly (readonly string[])[] = [ROW1_KEYS, ROW2_KEYS];

export const emptyLayout = (): HotbarLayout => ({ version: 0, barCount: DEFAULT_BAR_COUNT, slotsPerBar: DEFAULT_SLOTS_PER_BAR, slots: [] });

export const cellKeyOf = (bar: number, slot: number): string | null => BAR_KEYS[bar]?.[slot] ?? null;

export function locateKey(key: string): { readonly bar: number; readonly slot: number } | null {
  for (let bar = 0; bar < BAR_KEYS.length; bar += 1) {
    const slot = (BAR_KEYS[bar] ?? []).indexOf(key);
    if (slot >= 0) return { bar, slot };
  }
  return null;
}

/** 与服务端相同的口径：格越界或重复、内容为空都无效（服务端的错误码 B16 上线时再接）。 */
export function validateLayout(layout: HotbarLayout): "ok" | "invalid" {
  const seen = new Set<string>();
  for (const c of layout.slots) {
    const inRange = Number.isInteger(c.bar) && Number.isInteger(c.slot) && c.bar >= 0 && c.bar < layout.barCount && c.slot >= 0 && c.slot < layout.slotsPerBar;
    const id = c.entry.kind === "item" ? c.entry.itemTemplateId : c.entry.skillId;
    const id2 = `${c.bar}:${c.slot}`;
    if (!inRange || id === "" || seen.has(id2)) return "invalid";
    seen.add(id2);
  }
  return "ok";
}

/** 去掉某格（按键名）；其他格原样保留。键名不在栏里时原样返回。 */
export function withoutCell(layout: HotbarLayout, key: string): HotbarLayout {
  const at = locateKey(key);
  if (at === null) return layout;
  return { ...layout, slots: layout.slots.filter((c) => !(c.bar === at.bar && c.slot === at.slot)) };
}

export function withItemAt(layout: HotbarLayout, key: string, itemTemplateId: string): HotbarLayout {
  const at = locateKey(key);
  if (at === null) return layout;
  const cleared = withoutCell(layout, key);
  return { ...cleared, slots: [...cleared.slots, { bar: at.bar, slot: at.slot, entry: { kind: "item", itemTemplateId } }] };
}

export type HotbarSaveResult =
  | { readonly kind: "ok"; readonly layout: HotbarLayout }
  /** 期望版本过期：带回当前布局，调用方基于它重做。 */
  | { readonly kind: "stale"; readonly layout: HotbarLayout }
  | { readonly kind: "invalid" };

/** 快捷栏存储：本地实现与以后的服务端实现同一形状。 */
export interface HotbarStore {
  load(): HotbarLayout;
  save(layout: HotbarLayout, expectedVersion: number): HotbarSaveResult;
  subscribe(listener: () => void): () => void;
}

export type HotbarStorage = Pick<Storage, "getItem" | "setItem">;

const STORAGE_PREFIX = "shj.hotbar.";

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null;

function parseEntry(v: unknown): HotbarEntry | null {
  if (!isRecord(v)) return null;
  if (v["kind"] === "item" && typeof v["itemTemplateId"] === "string") return { kind: "item", itemTemplateId: v["itemTemplateId"] };
  if (v["kind"] === "skill" && typeof v["skillId"] === "string") return { kind: "skill", skillId: v["skillId"] };
  return null;
}

function parseLayout(raw: unknown): HotbarLayout | null {
  if (!isRecord(raw) || typeof raw["version"] !== "number" || typeof raw["barCount"] !== "number" || typeof raw["slotsPerBar"] !== "number" || !Array.isArray(raw["slots"])) return null;
  const slots: HotbarCell[] = [];
  for (const s of raw["slots"] as unknown[]) {
    const entry = isRecord(s) ? parseEntry(s["entry"]) : null;
    if (!isRecord(s) || entry === null || typeof s["bar"] !== "number" || typeof s["slot"] !== "number") return null;
    slots.push({ bar: s["bar"], slot: s["slot"], entry });
  }
  const layout: HotbarLayout = { version: raw["version"], barCount: raw["barCount"], slotsPerBar: raw["slotsPerBar"], slots };
  return validateLayout(layout) === "ok" ? layout : null;
}

function readStored(storage: HotbarStorage | null, name: string): HotbarLayout {
  if (storage === null) return emptyLayout();
  try {
    const text = storage.getItem(name);
    return (text === null ? null : parseLayout(JSON.parse(text))) ?? emptyLayout();
  } catch {
    return emptyLayout();
  }
}

/** 按角色存本地；存储不可用或内容损坏时退回内存，界面照常工作（快捷栏是便利，不是资产事实）。 */
export function createLocalHotbarStore(storage: HotbarStorage | null, roleId: string): HotbarStore {
  const name = `${STORAGE_PREFIX}${roleId}`;
  let current = readStored(storage, name);
  const listeners = new Set<() => void>();
  return {
    load: () => current,
    save(layout, expectedVersion) {
      if (expectedVersion !== current.version) return { kind: "stale", layout: current };
      if (validateLayout(layout) !== "ok") return { kind: "invalid" };
      current = { ...layout, version: current.version + 1 };
      try {
        storage?.setItem(name, JSON.stringify(current));
      } catch {
        // 存不下就只留在内存里。
      }
      listeners.forEach((l) => l());
      return { kind: "ok", layout: current };
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}

/** 取浏览器本地存储；访问本身可能抛错，取不到时返回 null。 */
export function browserHotbarStorage(): HotbarStorage | null {
  try {
    return typeof window === "undefined" ? null : window.localStorage;
  } catch {
    return null;
  }
}
