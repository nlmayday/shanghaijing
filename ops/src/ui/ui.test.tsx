// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { ResultState } from "../api/client";
import { TEXT } from "../i18n/zh";
import { MetaBar } from "./MetaBar";
import { activeOverrides, NO_OVERRIDES, OverrideBanner, OverridePanel, type OverrideState } from "./OverridePanel";
import { ResultArea } from "./ResultArea";
import { useState } from "react";

afterEach(cleanup);

const STATES: readonly ResultState[] = [
  { kind: "loading" },
  { kind: "empty" },
  { kind: "ok", request: { sceneType: "PVE" }, response: { meta: { configHash: "ab" }, normalDamage: "106", crit: { effectiveChanceBps: 5500 }, steps: [{ stage: "attack_sample", normalValue: 100 }] } },
  { kind: "error", code: "ERROR_CODE_INVALID_ARGUMENT", detail: "scene_type" },
  { kind: "disabled", detail: "等 P0-D11" },
];

describe("结果区五种状态", () => {
  it.each(STATES.map((s) => [s.kind, s] as const))("%s", (kind, state) => {
    const { container } = render(<ResultArea state={state} />);
    const el = container.querySelector(`[data-state="${kind}"]`);
    expect(el).not.toBeNull();
    switch (state.kind) {
      case "empty":
        expect(el?.textContent).toBe(TEXT.stateEmpty);
        break;
      case "loading":
        expect(el?.getAttribute("aria-busy")).toBe("true");
        break;
      case "ok":
        expect(el?.textContent).toContain("106");
        expect(el?.textContent).toContain("55%"); // 万分比按后缀显示为百分比
        expect(el?.textContent).toContain("attack_sample");
        expect(el?.textContent).not.toContain("configHash"); // meta 在页头显示
        break;
      case "error":
        expect(el?.getAttribute("role")).toBe("alert");
        expect(el?.textContent).toContain("ERROR_CODE_INVALID_ARGUMENT");
        break;
      case "disabled":
        expect(el?.textContent).toContain("等 P0-D11");
        break;
    }
  });

  it("加载中显示任务进度", () => {
    const { container } = render(<ResultArea state={{ kind: "loading", progressBps: 2500 }} />);
    expect(container.textContent).toContain("25%");
  });
});

describe("页头审计信息", () => {
  it("显示配置哈希、公式版本、种子，并复制输入输出", async () => {
    let copied = "";
    render(
      <MetaBar
        request={{ sceneType: "PVE" }}
        response={{ meta: { configHash: "0123456789abcdef", formulaVersion: "fv-1", seed: "7" }, normalDamage: "106" }}
        writeClipboard={async (t) => {
          copied = t;
        }}
      />,
    );
    expect(screen.getByTestId("config-hash").textContent).toBe("0123456789ab");
    expect(screen.getByTestId("seed").textContent).toBe("7");
    fireEvent.click(screen.getByText(TEXT.copy));
    await screen.findByText(TEXT.copied);
    expect(copied).toContain("config_hash=0123456789abcdef");
    expect(copied).toContain('request={"sceneType":"PVE"}');
    expect(copied).toContain('"normalDamage":"106"');
  });
});

function Harness(): React.ReactNode {
  const [s, setS] = useState<OverrideState>(NO_OVERRIDES);
  return (
    <>
      <OverrideBanner state={s} />
      <OverridePanel state={s} onChange={setS} paramKeys={["param:A-V1/x"]} />
      <span data-testid="active">{JSON.stringify(activeOverrides(s))}</span>
    </>
  );
}

describe("参数覆盖面板", () => {
  it("打开时页面顶部一直显示“当前为覆盖结果”，关闭后消失且不再发送覆盖项", () => {
    render(<Harness />);
    expect(screen.queryByTestId("override-banner")).toBeNull();
    fireEvent.click(screen.getByText(TEXT.overrideOpen));
    expect(screen.getByTestId("override-banner").textContent).toBe(TEXT.overrideBanner);
    fireEvent.click(screen.getByText(TEXT.overrideAdd));
    fireEvent.change(screen.getByPlaceholderText(TEXT.overrideKey), { target: { value: "row:loot/loot_profiles/normal/equipment_roll_bps" } });
    fireEvent.change(screen.getByPlaceholderText(TEXT.overrideValue), { target: { value: "300" } });
    expect(screen.getByTestId("override-banner")).not.toBeNull();
    expect(screen.getByTestId("active").textContent).toContain("equipment_roll_bps");
    fireEvent.click(screen.getByText(TEXT.overrideClose));
    expect(screen.queryByTestId("override-banner")).toBeNull();
    expect(screen.getByTestId("active").textContent).toBe("[]");
  });
});
