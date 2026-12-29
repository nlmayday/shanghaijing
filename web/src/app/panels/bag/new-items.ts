// “新获得”标记（总指挥 2026-12-02 裁决：客户端本地判定；2026-12-26 做轻，不做服务端已读状态）。
// 实例（P2-S07i）：服务端获得时间 acquired_at_unix_ms 晚于本机记的“上次关背包时见过的最晚获得时间”的标新；0＝未知，不算新。
//   记的是服务端时刻（见过的最晚获得时间），不用本机时钟，避免两边时钟差。没有记录时以第一次看到的背包为基准。
// 堆叠：StackView 不带获得时间，照旧按本次登录以来的增量判定（第一次拿到的整份背包是基准）。
// 悬停或打开对应品类页签后清除。

export interface NewItemEntry {
  readonly id: string;
  /** 服务端获得时间（Unix 毫秒）；堆叠为 null。 */
  readonly acquiredAtMs: number | null;
}

export interface NewItemTracker {
  /** 背包当前的物品（每次视图变化时给）。 */
  observe(entries: readonly NewItemEntry[]): void;
  isNew(id: string): boolean;
  /** 悬停了这件：清除。 */
  seen(id: string): void;
  /** 打开了某个品类页签：清除这一批。 */
  seenAll(ids: readonly string[]): void;
  /** 关背包时要存的时刻：原记录与见过的最晚获得时间取大。 */
  mark(): number;
  /** 每次标记变化加一，界面据此重绘。 */
  version(): number;
}

const sameSet = (a: ReadonlySet<string>, b: ReadonlySet<string>): boolean => a.size === b.size && [...a].every((id) => b.has(id));

/** since：本机记的上次时刻；没有记录为 null。 */
export function createNewItemTracker(since: number | null = null): NewItemTracker {
  let baseline = since;
  let latest = since ?? 0;
  let knownStacks: ReadonlySet<string> | null = null;
  let cleared: ReadonlySet<string> = new Set();
  let fresh: ReadonlySet<string> = new Set();
  let ver = 0;
  const setFresh = (next: ReadonlySet<string>): void => {
    if (sameSet(next, fresh)) return;
    fresh = next;
    ver += 1;
  };
  const stampedNew = (entries: readonly NewItemEntry[], base: number): string[] =>
    entries.filter((e) => e.acquiredAtMs !== null && e.acquiredAtMs > 0 && e.acquiredAtMs > base && !cleared.has(e.id)).map((e) => e.id);
  const addedStacks = (stackIds: readonly string[]): string[] => {
    const prev = knownStacks;
    knownStacks = new Set(stackIds);
    return prev === null ? [] : stackIds.filter((id) => !prev.has(id));
  };
  return {
    observe(entries) {
      const maxStamp = entries.reduce((m, e) => Math.max(m, e.acquiredAtMs ?? 0), 0);
      if (baseline === null) baseline = maxStamp;
      latest = Math.max(latest, maxStamp);
      const stackIds = entries.filter((e) => e.acquiredAtMs === null).map((e) => e.id);
      const stackSet = new Set(stackIds);
      const added = addedStacks(stackIds);
      const keptStacks = [...fresh].filter((id) => stackSet.has(id));
      setFresh(new Set([...keptStacks, ...added, ...stampedNew(entries, baseline)]));
    },
    isNew: (id) => fresh.has(id),
    seen(id) {
      cleared = new Set([...cleared, id]);
      if (!fresh.has(id)) return;
      setFresh(new Set([...fresh].filter((x) => x !== id)));
    },
    seenAll(ids) {
      const drop = new Set(ids);
      cleared = new Set([...cleared, ...ids]);
      setFresh(new Set([...fresh].filter((x) => !drop.has(x))));
    },
    mark: () => latest,
    version: () => ver,
  };
}

/** 本机记的时刻（按角色存）：打开背包时读，关背包时写。 */
export interface NewItemMark {
  load(): number | null;
  save(ms: number): void;
}

export type NewItemStorage = Pick<Storage, "getItem" | "setItem">;

const MARK_PREFIX = "shj.bag.new_since.";

/** 存储不可用或内容损坏时当作没有记录；写不进去就算了（角标是便利提示，不是资产事实）。 */
export function createNewItemMark(storage: NewItemStorage | null, characterId: string): NewItemMark {
  const name = `${MARK_PREFIX}${characterId}`;
  return {
    load() {
      if (storage === null || characterId === "") return null;
      try {
        const n = Number(storage.getItem(name) ?? "");
        return Number.isFinite(n) && n > 0 ? n : null;
      } catch {
        return null;
      }
    },
    save(ms) {
      if (storage === null || characterId === "" || ms <= 0) return;
      try {
        storage.setItem(name, String(ms));
      } catch {
        // 存不下就只留在本次。
      }
    },
  };
}

/** 取浏览器本地存储；访问本身可能抛错，取不到时返回 null。 */
export function browserNewItemStorage(): NewItemStorage | null {
  try {
    return typeof window === "undefined" ? null : window.localStorage;
  } catch {
    return null;
  }
}
