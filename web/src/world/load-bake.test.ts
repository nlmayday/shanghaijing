import { describe, expect, it } from "vitest";
import { baseMapId, bakeUrl, loadBake } from "./load-bake";
import { readSampleJson } from "./predict/testing";

const ok = (body: unknown): typeof fetch => (() => Promise.resolve(new Response(JSON.stringify(body)))) as typeof fetch;

describe("读取烘焙产物", () => {
  it("取回并解析", async () => {
    const baked = await loadBake("test_s05_square", ok(readSampleJson("expected.bake.json")));
    expect(baked.mapId).toBe("test_s05_square");
  });

  it("HTTP 失败、结构不对、地图 ID 不符都抛错，不退回默认地图", async () => {
    const fail = (() => Promise.resolve(new Response("", { status: 404 }))) as typeof fetch;
    await expect(loadBake("w01", fail)).rejects.toThrow(/404/);
    await expect(loadBake("w01", ok({}))).rejects.toThrow(/bake/);
    await expect(loadBake("w01", ok(readSampleJson("expected.bake.json")))).rejects.toThrow(/map_id/);
  });

  // 总指挥 2026-12-29：试验场实例的地图 ID 带 #rN 后缀（test_range#r3、按 w01 复制的 w01#r1），去掉后缀取同一份烘焙文件；没有后缀的照旧。
  it("地图 ID 带 #rN 后缀：去掉后缀取烘焙文件", async () => {
    expect(baseMapId("test_range#r3")).toBe("test_range");
    expect(baseMapId("w01#r1")).toBe("w01");
    expect(baseMapId("w01")).toBe("w01");
    expect(bakeUrl("test_range#r3")).toBe("maps/test_range/map.bake.json");
    expect(bakeUrl("w01#r1")).toBe("maps/w01/map.bake.json");
    expect(bakeUrl("w01")).toBe("maps/w01/map.bake.json");
    const urls: string[] = [];
    const spy = ((url: string) => {
      urls.push(url);
      return Promise.resolve(new Response(JSON.stringify(readSampleJson("expected.bake.json"))));
    }) as typeof fetch;
    const baked = await loadBake("test_s05_square#r3", spy);
    expect(urls).toEqual(["maps/test_s05_square/map.bake.json"]);
    expect(baked.mapId).toBe("test_s05_square");
  });

  it("只认结尾的 #r 加数字：别的写法不改", () => {
    expect(baseMapId("w01#x")).toBe("w01#x");
    expect(baseMapId("w01#r")).toBe("w01#r");
  });
});
