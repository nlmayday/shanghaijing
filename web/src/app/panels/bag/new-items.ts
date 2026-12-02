// “新获得”标记（总指挥 2026-12-02 裁决：客户端本地判定，不加协议）。
// 第一次拿到的整份背包是基准；之后新出现的实例标“新”，悬停或打开对应品类页签后清除。
// 只记在内存里：重新登录后基准重算，不跨登录保留。

export interface NewItemTracker {
  /** 背包当前的实例 ID（每次视图变化时给）。第一次调用设基准。 */
  observe(ids: readonly string[]): void;
  isNew(id: string): boolean;
  /** 悬停了这件：清除。 */
  seen(id: string): void;
  /** 打开了某个品类页签：清除这一批。 */
  seenAll(ids: readonly string[]): void;
  /** 每次标记变化加一，界面据此重绘。 */
  version(): number;
}

export function createNewItemTracker(): NewItemTracker {
  let known: ReadonlySet<string> | null = null;
  let fresh: ReadonlySet<string> = new Set();
  let ver = 0;
  const setFresh = (next: ReadonlySet<string>): void => {
    if (next.size === fresh.size && [...next].every((id) => fresh.has(id))) return;
    fresh = next;
    ver += 1;
  };
  return {
    observe(ids) {
      const now = new Set(ids);
      if (known === null) {
        known = now;
        return;
      }
      const prev = known;
      const added = ids.filter((id) => !prev.has(id));
      known = now;
      setFresh(new Set([...[...fresh].filter((id) => now.has(id)), ...added]));
    },
    isNew: (id) => fresh.has(id),
    seen(id) {
      if (!fresh.has(id)) return;
      setFresh(new Set([...fresh].filter((x) => x !== id)));
    },
    seenAll(ids) {
      const drop = new Set(ids);
      setFresh(new Set([...fresh].filter((x) => !drop.has(x))));
    },
    version: () => ver,
  };
}
