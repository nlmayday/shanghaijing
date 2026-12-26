// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useRef, type ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { hasMoreBelow, useMoreBelow } from "./more-below";

describe("下方还有内容（滚动区底部渐隐的开关）", () => {
  it("内容没超出：没有", () => {
    expect(hasMoreBelow({ scrollHeight: 300, clientHeight: 300, scrollTop: 0 })).toBe(false);
  });
  it("超出且没滚到底：有；滚到底（容 1 像素误差）：没有", () => {
    expect(hasMoreBelow({ scrollHeight: 500, clientHeight: 300, scrollTop: 0 })).toBe(true);
    expect(hasMoreBelow({ scrollHeight: 500, clientHeight: 300, scrollTop: 199.5 })).toBe(false);
  });
});

// 总指挥 2026-12-26：功法页左列内容超出时底部没有渐隐。挂钩只量挂上时就在的子元素，后来才渲染出来的内容
// （数据到了才出的功法列表）不会触发重算。内容变化（增删子元素）时也要重算：超出时打标记，滚到底时去掉。
describe("useMoreBelow：内容后来才出现也能打上标记", () => {
  const dims = { scrollHeight: 300, clientHeight: 300 };
  const restore: (() => void)[] = [];
  beforeEach(() => {
    for (const key of ["scrollHeight", "clientHeight"] as const) {
      const before = Object.getOwnPropertyDescriptor(HTMLElement.prototype, key);
      Object.defineProperty(HTMLElement.prototype, key, { configurable: true, get: () => dims[key] });
      restore.push(() => (before === undefined ? Reflect.deleteProperty(HTMLElement.prototype, key) : Object.defineProperty(HTMLElement.prototype, key, before)));
    }
  });
  afterEach(() => {
    cleanup();
    restore.splice(0).forEach((r) => r());
    dims.scrollHeight = 300;
  });

  function Column({ rows }: { readonly rows: number }): ReactElement {
    const ref = useRef<HTMLDivElement>(null);
    const more = useMoreBelow(ref);
    return (
      <div ref={ref} data-testid="col" data-overflow={more ? true : undefined}>
        {Array.from({ length: rows }, (_, i) => (
          <p key={i}>{i}</p>
        ))}
      </div>
    );
  }

  it("挂上时没超出；后来内容多了超出：打标记；滚到底：去掉", async () => {
    const r = render(<Column rows={1} />);
    const col = screen.getByTestId("col");
    expect(col.hasAttribute("data-overflow")).toBe(false);
    dims.scrollHeight = 600;
    r.rerender(<Column rows={8} />);
    await waitFor(() => expect(col.hasAttribute("data-overflow")).toBe(true));
    col.scrollTop = 300;
    fireEvent.scroll(col);
    expect(col.hasAttribute("data-overflow")).toBe(false);
  });
});
