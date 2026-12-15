// @vitest-environment jsdom
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { PickupToasts } from "./PickupToasts";
import type { GainToast } from "./pickup-toasts";

afterEach(cleanup);

const toast = (id: number, name: string, count: number, quality: GainToast["quality"] = "fan"): GainToast => ({ id, name, quality, count, untilMs: 9_999 });

describe("拾取提示（总指挥 2026-12-14：技能栏上方，品质色，约 2 秒淡出，最多 3 行，同物合并 ×N）", () => {
  it("每行“获得 名称 ×数量”，按品质上色", () => {
    render(<PickupToasts read={() => [toast(1, "青石砂", 2), toast(2, "月痕青锋", 1, "ling")]} />);
    const rows = within(screen.getByTestId("hud-pickup-toasts")).getAllByRole("listitem");
    expect(rows.map((r) => r.textContent)).toEqual(["获得 青石砂 ×2", "获得 月痕青锋 ×1"]);
    expect(rows[1]?.style.getPropertyValue("--toast-color")).toBe("var(--q-ling)");
  });

  // 总指挥 2026-12-15：战场上看不见。名称用品质色，数量用白色，分开成两段才能分别上色。
  it("名称与数量分开：名称一段（品质色），数量一段（白色）", () => {
    render(<PickupToasts read={() => [toast(1, "青石砂", 2)]} />);
    const row = within(screen.getByTestId("hud-pickup-toasts")).getByRole("listitem");
    expect(row.querySelector(".hud-pickup-toast__name")?.textContent).toBe("青石砂");
    expect(row.querySelector(".hud-pickup-toast__count")?.textContent).toBe("×2");
  });

  it("没有提示时不渲染", () => {
    render(<PickupToasts read={() => []} />);
    expect(screen.queryByTestId("hud-pickup-toasts")).toBeNull();
  });
});
