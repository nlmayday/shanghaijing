// @vitest-environment jsdom
import { act, cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { createAssetLoader } from "../assets/loader";
import { parseManifest, rid } from "../assets/manifest";
import { AssetProvider } from "../assets/react";
import { Icon } from "./Icon";

afterEach(cleanup);

const manifest = parseManifest({
  version: 1,
  entries: [
    { id: "SKL_QMJA1_DEFAULT_ICON_V001", type: "icon", file: "icons/SKL_QMJA1_DEFAULT_ICON_V001.png", width: 512, height: 512, placeholder: true, license: "SHJ_PLACEHOLDER" },
    { id: "EQP_BROKEN_DEFAULT_ICON_V001", type: "icon", file: "icons/EQP_BROKEN_DEFAULT_ICON_V001.png", width: 512, height: 512, placeholder: false, license: "X" },
  ],
});

function loader() {
  return createAssetLoader<HTMLImageElement>({
    baseUrl: "packs/",
    loadManifest: async () => manifest,
    fetchResource: async (url) => {
      if (url.includes("BROKEN")) throw new Error("x");
      const img = document.createElement("img");
      img.src = url;
      return img;
    },
    expectedBuild: null,
    report: () => undefined,
  });
}

async function renderIcon(id: string) {
  const l = loader();
  const view = render(
    <AssetProvider loader={l}>
      <Icon id={rid(id)} label="icon" />
    </AssetProvider>,
  );
  await act(async () => {
    await l.get(rid(id));
  });
  return view.container.querySelector("[data-asset-state]") as HTMLElement;
}

describe("图标组件", () => {
  it("加载完成显示图片；占位资源标出占位", async () => {
    const el = await renderIcon("SKL_QMJA1_DEFAULT_ICON_V001");
    expect(el.dataset["assetState"]).toBe("ready");
    expect(el.dataset["placeholder"]).toBe("true");
    expect(el.querySelector("img")?.getAttribute("src")).toMatch(/packs\/icons\/SKL_QMJA1_DEFAULT_ICON_V001\.png$/u);
  });

  it("清单里没有的 ID 显示占位，不是空白", async () => {
    const el = await renderIcon("SOL_NOPE_DEFAULT_ICON_V001");
    expect(el.dataset["assetState"]).toBe("missing");
    expect(el.querySelector("img")).toBeNull();
    expect(el.textContent).toBe("SOL");
  });

  it("加载失败同样显示占位", async () => {
    const el = await renderIcon("EQP_BROKEN_DEFAULT_ICON_V001");
    expect(el.dataset["assetState"]).toBe("failed");
    expect(el.textContent).toBe("EQP");
  });
});
