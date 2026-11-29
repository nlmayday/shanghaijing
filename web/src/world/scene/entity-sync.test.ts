import { describe, expect, it } from "vitest";
import { createEntitySync } from "./entity-sync";

interface View {
  readonly n: number;
  bound: number | null;
}

function setup() {
  let made = 0;
  const log: string[] = [];
  const sync = createEntitySync<View, { id: number }>({
    create: () => ({ n: (made += 1), bound: null }),
    enter: (v, e) => {
      v.bound = e.id;
      log.push(`enter:${e.id}`);
    },
    leave: (v) => {
      v.bound = null;
      log.push("leave");
    },
  });
  return { sync, log };
}

const table = (ids: readonly number[]): ReadonlyMap<bigint, { id: number }> => new Map(ids.map((i) => [BigInt(i), { id: i }] as const));

describe("实体进入与离开", () => {
  it("进入时创建显示对象，离开时归还对象池", () => {
    const { sync, log } = setup();
    sync.sync(table([1, 2]));
    expect(sync.size()).toBe(2);
    expect(sync.get(1n)?.bound).toBe(1);
    sync.sync(table([2]));
    expect(sync.size()).toBe(1);
    expect(sync.get(1n)).toBeUndefined();
    expect(sync.pooled()).toBe(1);
    expect(log).toEqual(["enter:1", "enter:2", "leave"]);
  });

  it("重复同步同一批实体不重复进入", () => {
    const { sync, log } = setup();
    sync.sync(table([1]));
    sync.sync(table([1]));
    expect(log).toEqual(["enter:1"]);
  });

  it("归还的对象被复用", () => {
    const { sync } = setup();
    sync.sync(table([1]));
    sync.sync(table([]));
    sync.sync(table([2]));
    expect(sync.created()).toBe(1);
    expect(sync.get(2n)?.n).toBe(1);
  });

  it("反复进出 1000 次显示对象数量不增长", () => {
    const { sync } = setup();
    const ids = Array.from({ length: 20 }, (_, i) => i + 1);
    for (let i = 0; i < 1000; i += 1) {
      sync.sync(table(ids));
      sync.sync(table([]));
    }
    expect(sync.size()).toBe(0);
    expect(sync.created()).toBe(20);
    expect(sync.pooled()).toBe(20);
  });

  it("forEach 给出当前实体数据", () => {
    const { sync } = setup();
    sync.sync(table([3, 4]));
    const seen: number[] = [];
    sync.forEach((id, _v, e) => seen.push(Number(id) * 10 + e.id));
    expect(seen.sort()).toEqual([33, 44]);
  });
});
