// 皮肤清单覆盖（docs/architecture/assets.md §6）：基础清单之上用 skins/<皮肤名>/manifest.json 覆盖同 ID 条目。
import { describe, expect, it, vi } from "vitest";
import { parseManifest } from "./manifest";
import { applySkin, loadPackManifest } from "./skin";

const entry = (id: string, file: string) => ({ id, type: "icon", file, width: 64, height: 64, placeholder: false, license: id });
const BASE = { version: 1, build: "b1", entries: [entry("UI_A_DEFAULT_ICON_V001", "icons/a.webp"), entry("UI_B_DEFAULT_ICON_V001", "icons/b.webp")] };
const SKIN = { version: 1, build: "s1", entries: [entry("UI_A_DEFAULT_ICON_V001", "icons/a-snow.webp"), entry("UI_C_DEFAULT_ICON_V001", "icons/c.webp")] };

describe("覆盖规则", () => {
  it("同 ID 换成皮肤的文件（路径相对皮肤目录）；皮肤里没有的 ID 用基础图；基础清单没有的 ID 不加", () => {
    const m = applySkin(parseManifest(BASE), parseManifest(SKIN), "skins/snow/");
    expect(m.entries.get("UI_A_DEFAULT_ICON_V001" as never)?.file).toBe("skins/snow/icons/a-snow.webp");
    expect(m.entries.get("UI_B_DEFAULT_ICON_V001" as never)?.file).toBe("icons/b.webp");
    expect(m.entries.has("UI_C_DEFAULT_ICON_V001" as never)).toBe(false);
    expect(m.build).toBe("b1");
  });
});

describe("序列帧图集的帧表路径同样换到皮肤目录", () => {
  it("frames 也加皮肤目录前缀", () => {
    const atlas = (file: string, frames: string) => ({ id: "MON_M101_DEFAULT_SPRITE_V001", type: "atlas", file, frames, width: 1, height: 1, placeholder: false, license: "X" });
    const m = applySkin(parseManifest({ version: 1, entries: [atlas("s/a.webp", "s/a.json")] }), parseManifest({ version: 1, entries: [atlas("s/b.webp", "s/b.json")] }), "skins/snow/");
    expect(m.entries.get("MON_M101_DEFAULT_SPRITE_V001" as never)).toMatchObject({ file: "skins/snow/s/b.webp", frames: "skins/snow/s/b.json" });
  });
});

describe("地标规格 fit：皮肤条目不带，沿用基础条目的（assets.md §9）", () => {
  it("皮肤没给 fit 用基础的；给了用皮肤的", () => {
    const fit = { srcSizePx: [10, 10], anchorPx: [5, 9], srcPxPerM: 96, shadowRadiiM: [1, 1] };
    const lm = (file: string, f?: unknown) => ({ ...entry("ENV_A_DEFAULT_LANDMARK_V001", file), type: "landmark", ...(f === undefined ? {} : { fit: f }) });
    const base = parseManifest({ version: 1, entries: [lm("l/a.webp", fit)] });
    expect(applySkin(base, parseManifest({ version: 1, entries: [lm("l/a-snow.webp")] }), "skins/snow/").entries.get("ENV_A_DEFAULT_LANDMARK_V001" as never)?.fit).toEqual(fit);
    const own = { ...fit, anchorPx: [4, 8] };
    expect(applySkin(base, parseManifest({ version: 1, entries: [lm("l/a-snow.webp", own)] }), "skins/snow/").entries.get("ENV_A_DEFAULT_LANDMARK_V001" as never)?.fit).toEqual(own);
  });
});

describe("读清单", () => {
  const ok = (body: unknown) => Promise.resolve(body);

  it("没配皮肤只读基础清单", async () => {
    const fetchJson = vi.fn(() => ok(BASE));
    const m = await loadPackManifest({ base: "packs/", skin: null }, fetchJson, () => undefined);
    expect(fetchJson).toHaveBeenCalledWith("packs/manifest.json");
    expect(fetchJson).toHaveBeenCalledTimes(1);
    expect(m.entries.size).toBe(2);
  });

  it("配了皮肤：读 <根>/skins/<名>/manifest.json 覆盖", async () => {
    const fetchJson = vi.fn((url: string) => ok(url.includes("skins/") ? SKIN : BASE));
    const m = await loadPackManifest({ base: "https://cdn.example.com/p/", skin: "snow" }, fetchJson, () => undefined);
    expect(fetchJson).toHaveBeenCalledWith("https://cdn.example.com/p/skins/snow/manifest.json");
    expect(m.entries.get("UI_A_DEFAULT_ICON_V001" as never)?.file).toBe("skins/snow/icons/a-snow.webp");
  });

  it("皮肤清单读不到或不合格：用基础清单，只上报不报错", async () => {
    const warn = vi.fn();
    for (const skinBody of [Promise.reject(new Error("404")), ok({ version: 9 })]) {
      const fetchJson = vi.fn((url: string) => (url.includes("skins/") ? skinBody : ok(BASE)));
      const m = await loadPackManifest({ base: "packs/", skin: "snow" }, fetchJson, warn);
      expect(m.entries.get("UI_A_DEFAULT_ICON_V001" as never)?.file).toBe("icons/a.webp");
    }
    expect(warn).toHaveBeenCalledTimes(2);
  });

  it("基础清单读不到照旧报错（由资源层降级）", async () => {
    await expect(loadPackManifest({ base: "packs/", skin: null }, () => Promise.reject(new Error("down")), () => undefined)).rejects.toThrow("down");
  });
});
