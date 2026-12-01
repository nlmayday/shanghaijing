import { describe, expect, it } from "vitest";
import { createQuestSeenStore, seenKey, type SeenStorage } from "./quest-seen";
import { quest } from "./test-helpers";

const memoryStorage = (): SeenStorage & { readonly data: Map<string, string> } => {
  const data = new Map<string, string>();
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v) };
};

const broken: SeenStorage = {
  getItem: () => {
    throw new Error("blocked");
  },
  setItem: () => {
    throw new Error("blocked");
  },
};

describe("红点已看记录（客户端本地，按任务 ID + 当前状态）", () => {
  it("键由任务 ID 与当前状态组成：状态变了就是新键", () => {
    expect(seenKey(quest("a", { state: "submittable" }))).not.toBe(seenKey(quest("a", { state: "in_progress" })));
    expect(seenKey(quest("a", { state: "submittable" }))).toBe(seenKey(quest("a", { state: "submittable" })));
  });

  it("记下后同一存储、同一角色再打开仍记得", () => {
    const storage = memoryStorage();
    const first = createQuestSeenStore(storage, "role-1");
    first.add("a#submittable");
    expect(createQuestSeenStore(storage, "role-1").keys().has("a#submittable")).toBe(true);
  });

  it("不同角色各记各的", () => {
    const storage = memoryStorage();
    createQuestSeenStore(storage, "role-1").add("a#submittable");
    expect(createQuestSeenStore(storage, "role-2").keys().has("a#submittable")).toBe(false);
  });

  it("存储不可用或内容损坏时退回内存记录，不报错", () => {
    const store = createQuestSeenStore(broken, "role-1");
    store.add("a#submittable");
    expect(store.keys().has("a#submittable")).toBe(true);
    const storage = memoryStorage();
    storage.data.set("shj.quest.seen.role-1", "{not json");
    expect(createQuestSeenStore(storage, "role-1").keys().size).toBe(0);
  });

  it("没有存储（null）时只记在内存里", () => {
    const store = createQuestSeenStore(null, "role-1");
    store.add("a#submittable");
    expect(store.keys().has("a#submittable")).toBe(true);
  });
});
