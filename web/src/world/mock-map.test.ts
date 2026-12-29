// 开发预览 #/world?mock=1&map=town01：模拟世界换成别的地图（美术接线截图用）；不合法或没给时用 w01。
import { describe, expect, it } from "vitest";
import { mockMapIdFrom } from "./mock-map";

describe("模拟世界的地图", () => {
  it("给了合法地图 ID 就用它", () => {
    expect(mockMapIdFrom("#/world?mock=1&map=town01", "w01")).toBe("town01");
    expect(mockMapIdFrom("#/world?mock=1&map=w02", "w01")).toBe("w02");
  });

  it("没给、空串或带路径符号时用默认", () => {
    expect(mockMapIdFrom("#/world?mock=1", "w01")).toBe("w01");
    expect(mockMapIdFrom("#/world?mock=1&map=", "w01")).toBe("w01");
    expect(mockMapIdFrom("#/world?mock=1&map=../x", "w01")).toBe("w01");
  });
});
