import { describe, expect, it, vi } from "vitest";
import { createAssetLoader, type AssetIssue, type AssetLoaderDeps } from "./loader";
import { parseManifest, rid, type ResourceId } from "./manifest";

const MANIFEST = {
  version: 1,
  build: "b1",
  entries: [
    { id: "SKL_QMJA1_DEFAULT_ICON_V001", type: "icon", file: "icons/SKL_QMJA1_DEFAULT_ICON_V001.png", width: 512, height: 512, placeholder: true, license: "SHJ_PLACEHOLDER" },
    { id: "EQP_EQHSWRIST_DEFAULT_ICON_V001", type: "icon", file: "icons/EQP_EQHSWRIST_DEFAULT_ICON_V001.png", width: 512, height: 512, placeholder: false, license: "X" },
    { id: "SOL_BIFANG_DEFAULT_ICON_V001", type: "icon", file: "icons/SOL_BIFANG_DEFAULT_ICON_V001.png", width: 512, height: 512, placeholder: true, license: "SHJ_PLACEHOLDER" },
  ],
};

function setup(over: Partial<AssetLoaderDeps<string>> = {}) {
  const issues: AssetIssue[] = [];
  const fetchResource = vi.fn(async (url: string) => `img:${url}`);
  const loader = createAssetLoader<string>({
    baseUrl: "packs/",
    loadManifest: async () => parseManifest(MANIFEST),
    fetchResource,
    expectedBuild: "b1",
    report: (i) => issues.push(i),
    ...over,
  });
  return { loader, issues, fetchResource };
}

const SKL = rid("SKL_QMJA1_DEFAULT_ICON_V001");

describe("资源 ID", () => {
  it("只接受资源 ID 形式的字符串", () => {
    expect(rid("SOL_BIFANG_DEFAULT_ICON_V001")).toBe("SOL_BIFANG_DEFAULT_ICON_V001");
    expect(() => rid("icons/a.png")).toThrow();
    expect(() => rid("skl_lower_icon_v001")).toThrow();
  });

  it("加载函数只收资源 ID，传文件路径时类型检查不过", async () => {
    const { loader } = setup();
    // @ts-expect-error 文件路径不是 ResourceId
    const r = await loader.get("icons/SKL_QMJA1_DEFAULT_ICON_V001.png");
    expect(r.status).toBe("missing");
  });
});

describe("清单", () => {
  it("缺字段的清单被拒绝", () => {
    expect(() => parseManifest({ version: 1, entries: [{ id: "SKL_A_B_ICON_V001", type: "icon" }] })).toThrow(/file/u);
    expect(() => parseManifest({ version: 2, entries: [] })).toThrow(/version/u);
    expect(() => parseManifest(null)).toThrow();
  });
});

describe("按 ID 加载", () => {
  it("存在时返回资源，带上是否占位", async () => {
    const { loader } = setup();
    const r = await loader.get(SKL);
    expect(r).toMatchObject({ status: "ready", value: "img:packs/icons/SKL_QMJA1_DEFAULT_ICON_V001.png?v=b1", placeholder: true });
  });

  it("不存在时回退到占位并记一条告警，不抛异常", async () => {
    const { loader, issues } = setup();
    const r = await loader.get(rid("SKL_NOPE_DEFAULT_ICON_V001"));
    expect(r.status).toBe("missing");
    expect(issues).toEqual([{ kind: "missing-id", id: "SKL_NOPE_DEFAULT_ICON_V001" }]);
  });

  it("同一资源并发请求十次只发一次网络请求", async () => {
    const { loader, fetchResource } = setup();
    const results = await Promise.all(Array.from({ length: 10 }, () => loader.get(SKL)));
    expect(fetchResource).toHaveBeenCalledTimes(1);
    expect(new Set(results.map((r) => r.status))).toEqual(new Set(["ready"]));
    await loader.get(SKL);
    expect(fetchResource).toHaveBeenCalledTimes(1);
  });

  it("单个资源加载失败不影响同一批其他资源", async () => {
    const fetchResource = vi.fn(async (url: string) => {
      if (url.includes("EQP_")) throw new Error("boom");
      return `img:${url}`;
    });
    const { loader, issues } = setup({ fetchResource });
    const all = await Promise.all(
      ["SKL_QMJA1_DEFAULT_ICON_V001", "EQP_EQHSWRIST_DEFAULT_ICON_V001", "SOL_BIFANG_DEFAULT_ICON_V001"].map((id) => loader.get(rid(id))),
    );
    expect(all.map((r) => r.status)).toEqual(["ready", "failed", "ready"]);
    expect(issues.map((i) => i.kind)).toEqual(["load-failed"]);
  });

  it("清单读取失败：全部回退占位，不抛异常", async () => {
    const { loader, issues } = setup({ loadManifest: async () => Promise.reject(new Error("404")) });
    expect((await loader.get(SKL)).status).toBe("failed");
    expect(issues.map((i) => i.kind)).toEqual(["manifest-failed"]);
  });

  it("peek 在加载完成前返回 loading，完成后同步返回结果（渲染循环里用，不等待）", async () => {
    const { loader } = setup();
    expect(loader.peek(SKL).status).toBe("loading");
    await loader.get(SKL);
    expect(loader.peek(SKL).status).toBe("ready");
  });
});

describe("清单版本", () => {
  it("清单版本与构建版本不一致时提示刷新，资源地址换成新版本号，不用旧缓存", async () => {
    const onStale = vi.fn();
    const { loader, issues, fetchResource } = setup({ expectedBuild: "b0", onStale });
    const r = await loader.get(SKL);
    expect(onStale).toHaveBeenCalledWith({ expected: "b0", actual: "b1" });
    expect(issues.map((i) => i.kind)).toEqual(["stale-manifest"]);
    expect(fetchResource.mock.calls[0]?.[0]).toBe("packs/icons/SKL_QMJA1_DEFAULT_ICON_V001.png?v=b1");
    expect(r.status).toBe("ready");
  });

  it("一致时不提示", async () => {
    const onStale = vi.fn();
    const { loader } = setup({ onStale });
    await loader.get(SKL);
    expect(onStale).not.toHaveBeenCalled();
  });
});

// 类型层：ResourceId 不能由普通字符串直接赋值
const typed: ResourceId = SKL;
// @ts-expect-error 普通字符串不是 ResourceId
const untyped: ResourceId = "SKL_QMJA1_DEFAULT_ICON_V001";
void typed;
void untyped;

describe("序列帧图集条目（P2-D16：type atlas，file 指图片，可选 frames 指帧表）", () => {
  const ATLAS = {
    version: 1,
    build: "b2",
    entries: [{ id: "MON_M101_DEFAULT_SPRITE_V001", type: "atlas", file: "sprites/MON_M101_DEFAULT_SPRITE_V001.1a2b3c4d.webp", frames: "sprites/MON_M101_DEFAULT_SPRITE_V001.5e6f7a8b.json", width: 2688, height: 1536, placeholder: false, license: "X" }],
  };
  const M101 = rid("MON_M101_DEFAULT_SPRITE_V001");

  it("清单保留 frames 字段；不是字符串时拒绝整份", () => {
    expect(parseManifest(ATLAS).entries.get(M101)?.frames).toBe("sprites/MON_M101_DEFAULT_SPRITE_V001.5e6f7a8b.json");
    expect(parseManifest(MANIFEST).entries.get(SKL)?.frames).toBeUndefined();
    expect(() => parseManifest({ ...ATLAS, entries: [{ ...ATLAS.entries[0], frames: 3 }] })).toThrow(/frames/u);
  });

  it("加载函数拿到条目与地址换算：图片与帧表地址都带根地址和版本参数", async () => {
    const seen: string[] = [];
    const { loader } = setup({
      loadManifest: async () => parseManifest(ATLAS),
      expectedBuild: "b2",
      fetchResource: async (url, entry, resolve) => {
        seen.push(url, entry.frames === undefined ? "" : resolve(entry.frames));
        return "ok";
      },
    });
    await loader.get(M101);
    expect(seen).toEqual(["packs/sprites/MON_M101_DEFAULT_SPRITE_V001.1a2b3c4d.webp?v=b2", "packs/sprites/MON_M101_DEFAULT_SPRITE_V001.5e6f7a8b.json?v=b2"]);
  });
});
