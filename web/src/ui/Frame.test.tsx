// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Frame } from "./Frame";

afterEach(cleanup);

describe("框（Frame）", () => {
  it("默认是实底框，带使用方的类名与其他属性", () => {
    const { container } = render(
      <Frame className="acct-card" data-testid="f">
        <span>x</span>
      </Frame>,
    );
    const el = container.firstElementChild as HTMLElement;
    expect(el.tagName).toBe("DIV");
    expect(el.className).toBe("ui-frame acct-card");
    expect(el.dataset["testid"]).toBe("f");
    expect(el.textContent).toBe("x");
  });

  it("毛玻璃与强调两个变体，可换成列表项元素", () => {
    const { container } = render(
      <ul>
        <Frame as="li" variant="glass" active>
          y
        </Frame>
      </ul>,
    );
    const el = container.querySelector("li") as HTMLElement;
    expect(el.classList.contains("ui-frame--glass")).toBe(true);
    expect(el.classList.contains("ui-frame--active")).toBe(true);
  });
});
