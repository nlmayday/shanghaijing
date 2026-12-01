import { describe, expect, it } from "vitest";
import { hoverColorKey, markOf } from "./hover";

describe("悬停与选中标记", () => {
  it("选中强于悬停：同一实体既悬停又选中显示选中", () => {
    expect(markOf(5n, 5n, 5n)).toBe("selected");
    expect(markOf(5n, null, 5n)).toBe("selected");
    expect(markOf(5n, 5n, null)).toBe("hover");
    expect(markOf(5n, 6n, 7n)).toBeNull();
    expect(markOf(5n, null, null)).toBeNull();
  });

  it("悬停颜色按关系：怪物与木桩用怪物色，其他玩家用玩家关系色", () => {
    expect(hoverColorKey("monster")).toBe("unit");
    expect(hoverColorKey("dummy")).toBe("unit");
    expect(hoverColorKey("player")).toBe("hover-player");
  });
});
