// 任务红点“已看”记录（P2-C08，总指挥裁决：客户端本地记录，不发服务端命令）。
// 按“任务 ID + 当前状态”记：状态变化后是新键，红点重新出现。按角色分开存。
// 存储不可用（无痕窗口、被禁用）或内容损坏时退回内存记录，界面照常工作。
import type { QuestEntry } from "./quest-model";

export type SeenStorage = Pick<Storage, "getItem" | "setItem">;

export interface QuestSeenStore {
  readonly keys: () => ReadonlySet<string>;
  readonly add: (key: string) => void;
}

const STORAGE_PREFIX = "shj.quest.seen.";

export function seenKey(entry: Pick<QuestEntry, "questId" | "state">): string {
  return `${entry.questId}#${entry.state}`;
}

function load(storage: SeenStorage | null, name: string): ReadonlySet<string> {
  if (storage === null) return new Set();
  try {
    const parsed: unknown = JSON.parse(storage.getItem(name) ?? "[]");
    return Array.isArray(parsed) ? new Set(parsed.filter((k): k is string => typeof k === "string")) : new Set();
  } catch {
    return new Set();
  }
}

function save(storage: SeenStorage | null, name: string, keys: ReadonlySet<string>): void {
  if (storage === null) return;
  try {
    storage.setItem(name, JSON.stringify([...keys]));
  } catch {
    // 存不下就只留在内存里：红点是便利提示，不是资产事实。
  }
}

export function createQuestSeenStore(storage: SeenStorage | null, roleId: string): QuestSeenStore {
  const name = `${STORAGE_PREFIX}${roleId}`;
  let current = load(storage, name);
  return {
    keys: () => current,
    add: (key) => {
      if (current.has(key)) return;
      current = new Set([...current, key]);
      save(storage, name, current);
    },
  };
}

/** 取浏览器本地存储；访问本身可能抛错（站点数据被禁用），取不到时返回 null。 */
export function browserSeenStorage(): SeenStorage | null {
  try {
    return typeof window === "undefined" ? null : window.localStorage;
  } catch {
    return null;
  }
}
