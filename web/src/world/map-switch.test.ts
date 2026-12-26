// 过城门、传送换图后按新图重建世界画面（town01 2026-12-17：从 w01 走进山海城仍画着 w01）。
import { describe, expect, it } from "vitest";
import { watchMapSwitch } from "./map-switch";

function fakeStore(mapId: string) {
  let state = { mapId };
  const listeners = new Set<() => void>();
  return {
    get: () => state,
    subscribe: (l: () => void) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    set(next: string) {
      state = { mapId: next };
      for (const l of [...listeners]) l();
    },
    count: () => listeners.size,
  };
}

const tick = () => new Promise((r) => setTimeout(r, 0));

describe("换图重建", () => {
  it("同一张图或空 mapId 不重建；换成另一张图重建一次", async () => {
    const store = fakeStore("w01");
    const calls: string[] = [];
    watchMapSwitch(store, "w01", async (id) => void calls.push(id));
    store.set("w01");
    store.set("");
    store.set("town01");
    store.set("town01");
    await tick();
    expect(calls).toEqual(["town01"]);
  });

  it("重建进行中又换图：等这次完了按最后一张再建一次，中间的跳过", async () => {
    const store = fakeStore("w01");
    const calls: string[] = [];
    let release = (): void => undefined;
    watchMapSwitch(store, "w01", (id) => {
      calls.push(id);
      return id === "town01" ? new Promise<void>((r) => (release = r)) : Promise.resolve();
    });
    store.set("town01");
    store.set("w02");
    store.set("w01x");
    expect(calls).toEqual(["town01"]);
    release();
    await tick();
    expect(calls).toEqual(["town01", "w01x"]);
  });

  it("重建失败也放开，下次换图照常；退订后不再回调", async () => {
    const store = fakeStore("w01");
    const calls: string[] = [];
    const off = watchMapSwitch(store, "w01", async (id) => {
      calls.push(id);
      if (id === "town01") throw new Error("boom");
    });
    store.set("town01");
    await tick();
    store.set("w02");
    await tick();
    expect(calls).toEqual(["town01", "w02"]);
    off();
    expect(store.count()).toBe(0);
    store.set("w01");
    await tick();
    expect(calls).toEqual(["town01", "w02"]);
  });

  it("一换图就先同步停掉旧会话（leave），再开始建新图；leave 在 rebuild 之前、同一次通知里", async () => {
    const store = fakeStore("w01");
    const log: string[] = [];
    watchMapSwitch(
      store,
      "w01",
      async (id) => {
        await tick();
        log.push(`rebuild ${id}`);
      },
      () => log.push("leave"),
    );
    store.set("town01");
    expect(log).toEqual(["leave"]);
    await tick();
    await tick();
    expect(log).toEqual(["leave", "rebuild town01"]);
  });
  // P2-C14：新图加载失败（烘焙取不到、会话建不起来）时报给调用方，由它回到角色选择并给恢复入口。
  it("重建失败：把失败的地图报给 onFailed", async () => {
    const store = fakeStore("w01");
    const failed: string[] = [];
    watchMapSwitch(store, "w01", async () => Promise.reject(new Error("bake http 404")), () => undefined, (id) => void failed.push(id));
    store.set("w02");
    await tick();
    await tick();
    expect(failed).toEqual(["w02"]);
  });
});
