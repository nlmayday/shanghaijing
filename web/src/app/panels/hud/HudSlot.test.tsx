// @vitest-environment jsdom
// 玩家改过的 HUD 布局（UI-SET-002）经上下文传给每一格：位置与尺寸取改后的规格，缩放过的块内容按原尺寸排、整体缩放。
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { rectById } from "./hud-layout";
import { HudLayoutProvider } from "./hud-layout-context";
import { Slot } from "./HudSlot";
import { editRects } from "./layout-edit";

afterEach(cleanup);

const vars = (id: string): CSSStyleDeclaration => screen.getByTestId(`hud-slot-${id}`).style;

describe("HUD 格子按玩家布局定位", () => {
  it("没有上下文时按默认规格，不加缩放层", () => {
    render(<Slot id="target"><span>t</span></Slot>);
    expect(vars("target").getPropertyValue("--hx")).toBe(String(rectById("target").x));
    expect(screen.getByTestId("hud-slot-target").querySelector(".hud__slot-scale")).toBeNull();
  });

  it("有改动时取改后的位置与尺寸；缩放过的块加缩放层，内容在里面", () => {
    const edits = { target: { dx: 16, dy: 8, scale: 1.2 } };
    const edited = editRects(edits).find((r) => r.id === "target");
    render(
      <HudLayoutProvider edits={edits}>
        <Slot id="target"><span data-testid="inner">t</span></Slot>
      </HudLayoutProvider>,
    );
    expect(vars("target").getPropertyValue("--hx")).toBe(String(edited?.x));
    expect(vars("target").getPropertyValue("--hw")).toBe(String(edited?.w));
    expect(vars("target").getPropertyValue("--hs")).toBe("1.2");
    expect(screen.getByTestId("inner").closest(".hud__slot-scale")).not.toBeNull();
  });

  it("只移动不缩放：不加缩放层", () => {
    render(
      <HudLayoutProvider edits={{ chat: { dx: 8, dy: -8, scale: 1 } }}>
        <Slot id="chat"><span>c</span></Slot>
      </HudLayoutProvider>,
    );
    expect(screen.getByTestId("hud-slot-chat").querySelector(".hud__slot-scale")).toBeNull();
  });
});
