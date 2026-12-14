// 境界窗口要的自己状态（节点、修为、战斗与安全区、最近一次节点提升），按字段引用缓存：
// 世界状态每 tick 换新 self 对象，相关字段没变就返回同一个对象，useSyncExternalStore 不会引起重绘。
import type { RealmLive } from "../app/panels/realm/ConnectedRealmWindow";

const EMPTY: RealmLive = { realmNode: 0, cultivation: null, inCombat: false, inSafeZone: true, lastNodeUp: null };

const same = (a: RealmLive, b: RealmLive): boolean =>
  a.realmNode === b.realmNode && a.cultivation === b.cultivation && a.inCombat === b.inCombat && a.inSafeZone === b.inSafeZone && a.lastNodeUp === b.lastNodeUp;

export function realmLiveReader(readSelf: () => RealmLive | null): () => RealmLive {
  let last = EMPTY;
  return () => {
    const self = readSelf();
    if (self === null) return EMPTY;
    const next: RealmLive = { realmNode: self.realmNode, cultivation: self.cultivation, inCombat: self.inCombat, inSafeZone: self.inSafeZone, lastNodeUp: self.lastNodeUp };
    if (!same(last, next)) last = next;
    return last;
  };
}
