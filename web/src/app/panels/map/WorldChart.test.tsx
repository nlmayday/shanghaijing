// @vitest-environment jsdom
// 世界地图底图（E 线 2026-12-29 交付，总指挥接线要求）：ENV_WORLD_OVERVIEW_ART_V001 按资源清单取图，
// 覆盖取景 0 24 100 70，垫在 .map-chart__ground 下面；图没到（加载中、缺图、占位）时照旧只有 CSS 底。
import { act, cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { createAssetLoader } from "../../../assets/loader";
import { parseManifest } from "../../../assets/manifest";
import { AssetProvider } from "../../../assets/react";
import { WorldChartView } from "./WorldChart";
import { worldChartOf } from "./world-chart";

afterEach(cleanup);

const ID = "ENV_WORLD_OVERVIEW_ART_V001";

function loaderWith(entries: readonly { readonly placeholder: boolean }[]) {
  const manifest = parseManifest({
    version: 1,
    entries: entries.map((e) => ({ id: ID, type: "art", file: `arts/${ID}.webp`, width: 1920, height: 1344, placeholder: e.placeholder, license: "X" })),
  });
  return createAssetLoader<HTMLImageElement>({
    baseUrl: "packs/",
    loadManifest: async () => manifest,
    fetchResource: async (url) => {
      const img = document.createElement("img");
      img.src = url;
      return img;
    },
    expectedBuild: null,
    report: () => undefined,
  });
}

async function show(entries: readonly { readonly placeholder: boolean }[]) {
  const view = render(
    <AssetProvider loader={loaderWith(entries)}>
      <WorldChartView chart={worldChartOf("w01")} />
    </AssetProvider>,
  );
  await act(async () => {
    await new Promise((r) => setTimeout(r, 0));
  });
  return view.container;
}

describe("世界地图底图", () => {
  it("图到了：按清单地址画一张 image，铺满取景 0 24 100 70，位于 .map-chart__ground 之前（下面）", async () => {
    const c = await show([{ placeholder: false }]);
    const art = c.querySelector<SVGImageElement>(".map-chart__art");
    expect(art?.getAttribute("href")).toContain(`arts/${ID}.webp`);
    expect([art?.getAttribute("x"), art?.getAttribute("y"), art?.getAttribute("width"), art?.getAttribute("height")]).toEqual(["0", "24", "100", "70"]);
    const ground = c.querySelector(".map-chart__ground");
    expect(art?.compareDocumentPosition(ground as Node) ?? 0).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(ground?.getAttribute("data-art")).toBe("ready");
  });

  it("没有图或只是占位：不画 image，CSS 底照旧", async () => {
    for (const entries of [[], [{ placeholder: true }]]) {
      const c = await show(entries);
      expect(c.querySelector(".map-chart__art")).toBeNull();
      expect(c.querySelector(".map-chart__ground")?.getAttribute("data-art")).toBe("none");
      cleanup();
    }
  });
});
