import { describe, expect, it } from "vitest";
import { resolveRoute } from "./routes";

describe("resolveRoute", () => {
  it("空 hash 与根路径都落到首屏", () => {
    expect(resolveRoute("", false)).toEqual({ kind: "home" });
    expect(resolveRoute("#/", false)).toEqual({ kind: "home" });
    expect(resolveRoute("#", false)).toEqual({ kind: "home" });
  });

  it("世界原型是懒加载的世界路由", () => {
    expect(resolveRoute("#/world", false)).toEqual({ kind: "world" });
    expect(resolveRoute("#/world/", false)).toEqual({ kind: "world" });
  });

  it("面板路由带面板 ID", () => {
    expect(resolveRoute("#/panel/demo", false)).toEqual({ kind: "panel", panelId: "demo" });
    expect(resolveRoute("#/panel/credits", false)).toEqual({ kind: "panel", panelId: "credits" });
  });

  it("未登记的面板 ID 视为未找到", () => {
    expect(resolveRoute("#/panel/nope", false)).toEqual({ kind: "not-found" });
  });

  it("开发页只在开发构建里可达", () => {
    expect(resolveRoute("#/dev/gallery", true)).toEqual({ kind: "dev", pageId: "gallery" });
    expect(resolveRoute("#/dev/gallery", false)).toEqual({ kind: "not-found" });
    // 整屏预览页（P1 界面打磨）：参数在问号后，不影响路由。
    expect(resolveRoute("#/dev/screens?s=hud", true)).toEqual({ kind: "dev", pageId: "screens" });
    expect(resolveRoute("#/dev/screens", false)).toEqual({ kind: "not-found" });
    // 精灵验收页（P2-C21）：一个精灵 8 方向 × 待机、走路、攻击。
    expect(resolveRoute("#/dev/sprites?id=MON_M101_DEFAULT_SPRITE_V001", true)).toEqual({ kind: "dev", pageId: "sprites" });
    expect(resolveRoute("#/dev/sprites", false)).toEqual({ kind: "not-found" });
  });

  it("其余路径都是未找到", () => {
    expect(resolveRoute("#/whatever", false)).toEqual({ kind: "not-found" });
  });

  it("忽略查询串", () => {
    expect(resolveRoute("#/world?units=200", false)).toEqual({ kind: "world" });
  });
});
