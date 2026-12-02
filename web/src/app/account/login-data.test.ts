import { describe, expect, it } from "vitest";
import { defaultServerId, sortAnnouncements, type Announcement, type ServerEntry } from "./login-data";
import { clearRememberedAccount, readRememberedAccount, writeRememberedAccount, type KeyValueStorage } from "./remembered-account";

const server = (over: Partial<ServerEntry> & { id: string }): ServerEntry => ({
  name: over.id,
  status: "normal",
  recommended: false,
  ...over,
});

describe("默认区服", () => {
  it("优先推荐且未维护的区服", () => {
    const list = [server({ id: "a" }), server({ id: "b", recommended: true, status: "maintenance" }), server({ id: "c", recommended: true })];
    expect(defaultServerId(list)).toBe("c");
  });

  it("没有推荐时取第一个未维护的；全在维护取第一个；空列表为 null", () => {
    expect(defaultServerId([server({ id: "a", status: "maintenance" }), server({ id: "b" })])).toBe("b");
    expect(defaultServerId([server({ id: "a", status: "maintenance" })])).toBe("a");
    expect(defaultServerId([])).toBeNull();
  });
});

describe("公告排序", () => {
  const note = (id: string, priority: number, at: number): Announcement => ({ id, title: id, body: "", publishedAtMs: at, priority });
  it("优先级高的在前，同级新的在前，不改原数组", () => {
    const input = [note("old", 0, 1), note("pin", 5, 1), note("new", 0, 9)];
    expect(sortAnnouncements(input).map((n) => n.id)).toEqual(["pin", "new", "old"]);
    expect(input.map((n) => n.id)).toEqual(["old", "pin", "new"]);
  });
});

function memoryStorage(): KeyValueStorage & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v), removeItem: (k) => void data.delete(k) };
}

describe("记住账号", () => {
  it("写入后能读回，清除后为空；只存账号名", () => {
    const s = memoryStorage();
    expect(readRememberedAccount(s)).toBeNull();
    writeRememberedAccount(s, "alice");
    expect(readRememberedAccount(s)).toBe("alice");
    expect([...s.data.values()]).toEqual(["alice"]);
    clearRememberedAccount(s);
    expect(readRememberedAccount(s)).toBeNull();
  });

  it("存储不可用（抛错、没有）时不报错，读到空", () => {
    const blocked = (): never => {
      throw new Error("blocked");
    };
    const bad: KeyValueStorage = { getItem: blocked, setItem: blocked, removeItem: blocked };
    expect(readRememberedAccount(bad)).toBeNull();
    expect(() => writeRememberedAccount(bad, "a")).not.toThrow();
    expect(() => clearRememberedAccount(bad)).not.toThrow();
    expect(readRememberedAccount(null)).toBeNull();
  });
});
