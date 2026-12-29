// 开发预览 #/world?mock=1&map=town01：模拟世界换成别的地图（美术接线截图用）；不合法或没给时用 w01。
import { describe, expect, it } from "vitest";
import { mockMapIdFrom, mockSpawnFrom, mockTemplatesFrom } from "./mock-map";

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

describe("模拟世界的出生位置 &at=x,y（米）", () => {
  it("两个非负数时换成毫米", () => {
    expect(mockSpawnFrom("#/world?mock=1&at=120,45.5")).toEqual({ xMm: 120000, yMm: 45500 });
  });

  it("没给或格式不对时不换", () => {
    expect(mockSpawnFrom("#/world?mock=1")).toBeNull();
    expect(mockSpawnFrom("#/world?mock=1&at=12")).toBeNull();
    expect(mockSpawnFrom("#/world?mock=1&at=a,b")).toBeNull();
    expect(mockSpawnFrom("#/world?mock=1&at=-1,3")).toBeNull();
  });
});

describe("模拟世界刷的怪 &monsters=m103,m106", () => {
  it("给了就按列表刷，只认小写字母、数字与下划线", () => {
    expect(mockTemplatesFrom("#/world?mock=1&monsters=m103,m106", ["m101"])).toEqual(["m103", "m106"]);
    expect(mockTemplatesFrom("#/world?mock=1&monsters=m103,../x", ["m101"])).toEqual(["m103"]);
  });
  it("没给或全不合格时用默认", () => {
    expect(mockTemplatesFrom("#/world?mock=1", ["m101"])).toEqual(["m101"]);
    expect(mockTemplatesFrom("#/world?mock=1&monsters=,", ["m101"])).toEqual(["m101"]);
  });
});
