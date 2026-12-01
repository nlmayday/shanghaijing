// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { t } from "../i18n";
import DebugPanel from "./DebugPanel";

afterEach(cleanup);

describe("世界页调试面板", () => {
  it("“返回首页”开发链接只在调试面板里（正式界面不显示，用户第二轮试玩）", () => {
    render(<DebugPanel probe={null} simulated={false} units={0} unitsMax={400} unitsStep={10} onUnits={() => undefined} zones onZones={() => undefined} />);
    const link = screen.getByRole("link", { name: t("loc.ui.app.back_home") });
    expect(link.getAttribute("href")).toBe("#/");
    expect(screen.getByTestId("world-debug").contains(link)).toBe(true);
  });
});
