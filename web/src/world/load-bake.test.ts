import { describe, expect, it } from "vitest";
import { loadBake } from "./load-bake";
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
});
