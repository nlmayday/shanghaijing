// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { HitVignette } from "./HitVignette";

afterEach(cleanup);

describe("受击红晕", () => {
  it("没受击不显示；每次受击重新挂载一次（重播动画）", () => {
    let trigger: () => void = () => undefined;
    render(<HitVignette bind={(t) => (trigger = t)} />);
    expect(screen.queryByTestId("world-hit-vignette")).toBeNull();
    act(() => trigger());
    const first = screen.getByTestId("world-hit-vignette");
    act(() => trigger());
    expect(screen.getByTestId("world-hit-vignette")).not.toBe(first);
  });
});
