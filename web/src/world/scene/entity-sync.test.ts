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

// 怪物死亡表现（手感裁定③）：死亡移除的实体先不归还，留着播倒下淡出，播完由调用方 release。
describe("离开后暂留", () => {
  function lingering(keepIds: readonly number[]) {
    const log: string[] = [];
    const sync = createEntitySync<View, { id: number }>({
      create: () => ({ n: 0, bound: null }),
      enter: (_v, e) => log.push(`enter:${e.id}`),
      leave: () => log.push("leave"),
      keep: (id) => keepIds.includes(Number(id)),
    });
    return { sync, log };
  }

  it("keep 为真的离开时不归还，不在 forEach 里，在 forEachLingering 里（带最后一份实体）；release 后才归还", () => {
    const { sync, log } = lingering([2]);
    sync.sync(table([1, 2]));
    sync.sync(table([1]));
    expect(log).toEqual(["enter:1", "enter:2"]);
    const live: number[] = [];
    sync.forEach((_id, _v, e) => live.push(e.id));
    expect(live).toEqual([1]);
    const held: number[] = [];
    sync.forEachLingering((_id, _v, e) => held.push(e.id));
    expect(held).toEqual([2]);
    sync.release(2n);
    expect(log).toEqual(["enter:1", "enter:2", "leave"]);
    expect(sync.pooled()).toBe(1);
  });

  it("暂留中的同一实体又进来：先归还旧的，再按新进入处理；clear 也归还暂留的", () => {
    const { sync, log } = lingering([2]);
    sync.sync(table([2]));
    sync.sync(table([]));
    sync.sync(table([2]));
    expect(log).toEqual(["enter:2", "leave", "enter:2"]);
    sync.sync(table([]));
    sync.clear();
    expect(log).toEqual(["enter:2", "leave", "enter:2", "leave"]);
  });
});
