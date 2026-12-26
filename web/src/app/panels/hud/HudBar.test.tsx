// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { HudBar, shieldSpan } from "./HudBar";

afterEach(cleanup);

// P2-C12 护盾条：护盾量画在生命条上（04_ux 护盾表现），量取服务端的宿主护盾总量，不在客户端算。
describe("护盾条的位置", () => {
  it("生命加护盾没满：接在生命后面", () => {
    expect(shieldSpan(60, 100, 20)).toEqual({ left: 0.6, width: 0.2 });
  });
  it("生命加护盾超过上限：从右端往回画，盖在生命上", () => {
    expect(shieldSpan(90, 100, 30)).toEqual({ left: 0.7, width: 0.3 });
  });
  it("护盾比上限还大：整条", () => {
    expect(shieldSpan(50, 100, 150)).toEqual({ left: 0, width: 1 });
  });
  it("没有护盾或上限为 0：不画", () => {
    expect(shieldSpan(50, 100, 0)).toBeNull();
    expect(shieldSpan(0, 0, 10)).toBeNull();
  });
});

describe("HudBar", () => {
  it("有护盾时生命条上多一段护盾，宽度按比例；没有时不画", () => {
    const { rerender } = render(<HudBar kind="hp" label="生命" value={60} max={100} shield={20} shieldText="护盾 20" />);
    const seg = screen.getByRole("progressbar").querySelector(".hud-bar__shield-fill") as HTMLElement;
    expect(seg.style.left).toBe("60%");
    expect(seg.style.width).toBe("20%");
    rerender(<HudBar kind="hp" label="生命" value={60} max={100} />);
    expect(screen.getByRole("progressbar").querySelector(".hud-bar__shield-fill")).toBeNull();
  });
});
