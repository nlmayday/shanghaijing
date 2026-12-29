// @vitest-environment jsdom
import { act, cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { createAssetLoader } from "../assets/loader";
import { parseManifest, rid } from "../assets/manifest";
import { createIconRenderer } from "./hud-icon";

afterEach(cleanup);

const manifest = parseManifest({
  version: 1,
  entries: [{ id: "UI_SAFEZONE_DEFAULT_ICON_V001", type: "icon", file: "icons/UI_SAFEZONE_DEFAULT_ICON_V001.png", width: 64, height: 64, placeholder: true, license: "SHJ_PLACEHOLDER" }],
});

const loader = () =>
  createAssetLoader<HTMLImageElement>({
    baseUrl: "packs/",
    loadManifest: async () => manifest,
    fetchResource: async (url) => Object.assign(document.createElement("img"), { src: url }),
    expectedBuild: null,
    report: () => undefined,
  });

const flush = (): Promise<void> => act(async () => void (await new Promise((r) => setTimeout(r, 0))));

describe("HUD 图标渲染（世界侧）", () => {
  it("清单里有的 ID：加载后显示图片，带无障碍名称", async () => {
    const l = loader();
    const icon = createIconRenderer(() => l);
    const view = render(icon(rid("UI_SAFEZONE_DEFAULT_ICON_V001"), "安全区"));
    await flush();
    const el = view.getByRole("img", { name: "安全区" });
    expect(el.getAttribute("data-asset-state")).toBe("ready");
    expect(el.querySelector("img")?.getAttribute("src")).toContain("UI_SAFEZONE_DEFAULT_ICON_V001.png");
  });

  it("清单里没有的 ID：显示占位，不抛异常，也不留空白", async () => {
    const l = loader();
    const icon = createIconRenderer(() => l);
    const view = render(icon(rid("UI_NOTHERE_DEFAULT_ICON_V001"), "不存在"));
    await flush();
    const el = view.getByRole("img", { name: "不存在" });
    expect(el.getAttribute("data-asset-state")).toBe("missing");
    expect(el.textContent).toBe("UI");
  });

  it("加载中先显示占位", () => {
    const l = loader();
    const icon = createIconRenderer(() => l);
    const view = render(icon(rid("UI_SAFEZONE_DEFAULT_ICON_V001"), "安全区"));
    expect(view.getByRole("img", { name: "安全区" }).getAttribute("data-asset-state")).toBe("loading");
  });

  // 状态字形（总指挥 2026-12-29）：清单里没有正式图时画调用方给的替代内容（SVG 字形），有图就用图。
  it("给了替代内容：图没到时画替代内容而不是域前缀；图到了用图", async () => {
    const l = loader();
    const icon = createIconRenderer(() => l);
    const missing = render(icon(rid("UI_NOTHERE_DEFAULT_ICON_V001"), "减速", <svg data-glyph="slow" />));
    await flush();
    expect(missing.getByRole("img", { name: "减速" }).querySelector("[data-glyph='slow']")).not.toBeNull();
    const ready = render(icon(rid("UI_SAFEZONE_DEFAULT_ICON_V001"), "安全区", <svg data-glyph="x" />));
    await flush();
    expect(ready.getByRole("img", { name: "安全区" }).querySelector("[data-glyph]")).toBeNull();
  });
});
