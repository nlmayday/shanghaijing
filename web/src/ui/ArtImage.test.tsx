// @vitest-environment jsdom
import { act, cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { createAssetLoader } from "../assets/loader";
import { parseManifest, rid } from "../assets/manifest";
import { AssetProvider } from "../assets/react";
import { ArtImage } from "./ArtImage";

afterEach(cleanup);

const manifest = parseManifest({
  version: 1,
  entries: [
    { id: "CHR_QMJ_DEFAULT_PORTRAIT_V001", type: "portrait", file: "portraits/CHR_QMJ_DEFAULT_PORTRAIT_V001.png", width: 1024, height: 1536, placeholder: false, license: "X" },
    { id: "UI_LOGIN_KEYART_ILLUST_V001", type: "illust", file: "arts/UI_LOGIN_KEYART_ILLUST_V001.png", width: 512, height: 512, placeholder: true, license: "SHJ_PLACEHOLDER" },
  ],
});

function loader() {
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

async function renderArt(id: string, alt?: string) {
  const l = loader();
  const view = render(
    <AssetProvider loader={l}>
      {alt === undefined ? <ArtImage id={rid(id)} className="x-art" /> : <ArtImage id={rid(id)} className="x-art" alt={alt} />}
    </AssetProvider>,
  );
  await act(async () => {
    await l.get(rid(id));
  });
  return view.container.querySelector(".x-art") as HTMLElement;
}

describe("美术图（ArtImage）", () => {
  it("正式美术按资源 ID 显示图片", async () => {
    const el = await renderArt("CHR_QMJ_DEFAULT_PORTRAIT_V001");
    expect(el.dataset["assetState"]).toBe("ready");
    expect(el.dataset["assetId"]).toBe("CHR_QMJ_DEFAULT_PORTRAIT_V001");
    expect(el.querySelector("img")?.getAttribute("src")).toMatch(/packs\/portraits\/CHR_QMJ_DEFAULT_PORTRAIT_V001\.png$/u);
  });

  it("占位图不显示（留给外层的 CSS 底），标为 placeholder", async () => {
    const el = await renderArt("UI_LOGIN_KEYART_ILLUST_V001");
    expect(el.dataset["assetState"]).toBe("placeholder");
    expect(el.querySelector("img")).toBeNull();
  });

  it("清单里没有的 ID 也不显示图片，不报错", async () => {
    const el = await renderArt("UI_LOGIN_KEYART_DIM_ILLUST_V001");
    expect(el.dataset["assetState"]).toBe("missing");
    expect(el.querySelector("img")).toBeNull();
  });

  it("没有说明文字时是装饰图，对读屏隐藏；有说明时带替代文字", async () => {
    const deco = await renderArt("CHR_QMJ_DEFAULT_PORTRAIT_V001");
    expect(deco.getAttribute("aria-hidden")).toBe("true");
    cleanup();
    const named = await renderArt("CHR_QMJ_DEFAULT_PORTRAIT_V001", "青冥剑宗");
    expect(named.getAttribute("aria-hidden")).toBeNull();
    expect(named.querySelector("img")?.getAttribute("alt")).toBe("青冥剑宗");
  });
});
