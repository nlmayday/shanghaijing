import { describe, expect, it } from "vitest";
import { takeWorldRecover, writeWorldRecover, type WorldRecoverStorage } from "./world-recover";

function memory(): WorldRecoverStorage & { readonly data: Map<string, string> } {
  const data = new Map<string, string>();
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v), removeItem: (k) => void data.delete(k) };
}

// P2-C14：跨图加载失败回到角色选择，选角页凭这条记录显示恢复入口（取一次就清掉，刷新不再出现）。
describe("跨图失败的恢复记录", () => {
  it("写入后取得到角色与地图，取一次就清掉", () => {
    const s = memory();
    writeWorldRecover(s, { characterId: "c1", mapId: "w02" });
    expect(takeWorldRecover(s)).toEqual({ characterId: "c1", mapId: "w02" });
    expect(takeWorldRecover(s)).toBeNull();
  });
  it("没有存储、内容损坏或缺字段：当作没有", () => {
    expect(takeWorldRecover(null)).toBeNull();
    const s = memory();
    s.data.set("shj.world.recover", "{oops");
    expect(takeWorldRecover(s)).toBeNull();
    s.data.set("shj.world.recover", JSON.stringify({ mapId: "w02" }));
    expect(takeWorldRecover(s)).toBeNull();
  });
});
