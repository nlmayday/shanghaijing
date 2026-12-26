// 手感裁定⑦：点到不可到达的地方，在落点画红叉：先略放大弹出，再淡出，共 castMs（配置）。只影响画面。
import { describe, expect, it } from "vitest";
import { clickMarkPose, CLICK_MARK_MS } from "./click-mark";

describe("不可达红叉", () => {
  it("出现时不透明、略放大，随后回到原大小并淡出，到时消失", () => {
    const start = clickMarkPose(0)!;
    expect(start.alpha).toBe(1);
    expect(start.scale).toBeGreaterThan(1);
    const mid = clickMarkPose(CLICK_MARK_MS * 0.75)!;
    expect(mid.alpha).toBeLessThan(1);
    expect(mid.scale).toBe(1);
    expect(clickMarkPose(CLICK_MARK_MS)).toBeNull();
  });
});
