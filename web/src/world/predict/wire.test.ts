import { describe, expect, it } from "vitest";
import { toPayload } from "./wire";

const reported = { xMm: 1200, yMm: 3400 };

describe("移动消息转协议负载", () => {
  it("方向意图带序号、角度与上报位置", () => {
    const p = toPayload({ kind: "direction", seq: 7, angleMdeg: 45000, reported });
    expect(p.case).toBe("moveIntent");
    if (p.case !== "moveIntent") return;
    expect(p.value.seq).toBe(7);
    expect(p.value.mode).toMatchObject({ case: "direction", value: { angleMdeg: 45000 } });
    expect(p.value.reportedPosition).toMatchObject(reported);
  });

  it("点地意图带折线路点", () => {
    const p = toPayload({ kind: "path", seq: 8, waypoints: [{ xMm: 1, yMm: 2 }, { xMm: 3, yMm: 4 }], reported });
    if (p.case !== "moveIntent" || p.value.mode.case !== "path") throw new Error("not a path intent");
    expect(p.value.mode.value.waypoints.map((w) => [w.xMm, w.yMm])).toEqual([[1, 2], [3, 4]]);
  });

  it("停止带朝向", () => {
    const p = toPayload({ kind: "stop", seq: 9, facingMdeg: 90000, reported });
    if (p.case !== "moveStop") throw new Error("not a stop");
    expect(p.value).toMatchObject({ seq: 9, facing: { angleMdeg: 90000 }, reportedPosition: reported });
  });
});
