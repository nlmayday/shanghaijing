// 开发预览：青冥男弟子八方向序列帧（DEC-173 试点，?sprite=qmj）。不进素材包，只在开发构建里由 URL 打开。
// 格子、列号、比例、步距都在图集旁的帧表 json 里（docs/architecture/assets.md §4），与正式资源走同一条路（atlas-sprite.ts）。
import { describe, expect, it, vi } from "vitest";
import type { AssetLoader } from "../../assets/loader";
import { rid } from "../../assets/manifest";
import { QMJ_DEV_ID, qmjRequested, qmjSheet, qmjStrideOverride, qmjTableUrl, withDevSprite } from "./qmj-dev";
import type { LoadedSprite } from "./sprite-loader";

describe("开关", () => {
  it("只认 sprite=qmj", () => {
    expect(qmjRequested("#/world?sprite=qmj")).toBe(true);
    expect(qmjRequested("#/world?sprite=other")).toBe(false);
    expect(qmjRequested("#/world")).toBe(false);
  });
});

describe("图集选择 &sheet=", () => {
  it("默认 Codex 图集；sheet=3d 选 3D 渲染图集；其他值回默认", () => {
    expect(qmjSheet("#/world?sprite=qmj")).toBe("codex");
    expect(qmjSheet("#/world?sprite=qmj&sheet=3d")).toBe("3d");
    expect(qmjSheet("#/world?sprite=qmj&sheet=xx")).toBe("codex");
  });

  it("读图集旁的帧表 json（相对资源包根地址）", () => {
    expect(qmjTableUrl("codex", "packs/")).toBe("packs/_wip/qmj/CHR_QMJ_LOCOMOTION_SPRITE_V001.json");
    expect(qmjTableUrl("3d", "packs/")).toBe("packs/_wip/qmj/CHR_QMJ_3D_LOCOMOTION_SPRITE_V001.json");
  });

  it("&stride= 覆盖帧表里的步距；没给或不合法时用帧表的（返回 null）", () => {
    expect(qmjStrideOverride("#/world?sprite=qmj")).toBeNull();
    expect(qmjStrideOverride("#/world?sprite=qmj&sheet=3d&stride=2.5")).toBe(2.5);
    expect(qmjStrideOverride("#/world?sprite=qmj&stride=-1")).toBeNull();
  });
});

describe("参数也可放在页面地址的 ? 后（测试机登录、选角后 #/world 不带参数）", () => {
  it("search 里的 sprite、sheet、stride 同样生效；hash 里的优先", () => {
    expect(qmjRequested("#/world", "?sprite=qmj")).toBe(true);
    expect(qmjSheet("#/world", "?sprite=qmj&sheet=3d")).toBe("3d");
    expect(qmjStrideOverride("#/world?stride=2", "?sprite=qmj&sheet=3d&stride=2.6")).toBe(2);
    expect(qmjRequested("#/world", "")).toBe(false);
  });
});

describe("加载器包装", () => {
  const loaded = { file: { images: ["sheet"], actions: {} }, sheets: [], frameTexture: () => null, scale: 0.5 } as LoadedSprite;

  it("预览 ID 返回就绪的图集；其他 ID 交给原加载器", async () => {
    const base: AssetLoader<LoadedSprite> = { get: vi.fn(async () => ({ status: "missing" }) as const), peek: vi.fn(() => ({ status: "loading" }) as const), subscribe: vi.fn(() => () => undefined) };
    const load = vi.fn(async () => loaded);
    const wrapped = withDevSprite(base, load);
    expect(wrapped.peek(QMJ_DEV_ID).status).toBe("loading");
    await expect(wrapped.get(QMJ_DEV_ID)).resolves.toMatchObject({ status: "ready", value: loaded });
    expect(wrapped.peek(QMJ_DEV_ID)).toMatchObject({ status: "ready", value: loaded });
    expect(load).toHaveBeenCalledTimes(1);
    wrapped.peek(rid("CHR_FLAREMALE_HEADSHORT_SPRITE_V001"));
    expect(base.peek).toHaveBeenCalled();
  });
});
