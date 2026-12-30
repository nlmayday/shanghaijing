import { MonsterRank } from "../../gen/shj/v1/world_pb";
// @vitest-environment jsdom
import { type Container, RenderLayer, Sprite, Text, Texture } from "pixi.js";
import { describe, expect, it } from "vitest";
import { createAssetLoader, type AssetLoader } from "../../assets/loader";
import { rid } from "../../assets/manifest";
import config from "../render-config.json";
import type { LoadedSprite } from "../sprites/sprite-loader";
import { createActor, recolorMatrix, tintMatrix } from "./actor";
import { PALETTE_KEYS, type Palette } from "./palette";

// jsdom 没有画布实现：滤镜构造只探测精度，返回 null 即可，避免“未实现”噪声。
HTMLCanvasElement.prototype.getContext = (() => null) as never;

const palette = Object.fromEntries(PALETTE_KEYS.map((k, i) => [k, 0x111111 * ((i % 14) + 1)])) as Palette;

function make(labelLayer?: RenderLayer) {
  const loader = createAssetLoader<LoadedSprite>({
    manifest: {},
    load: () => Promise.reject(new Error("none")),
    loadManifest: () => new Promise(() => undefined),
    report: () => undefined,
  } as never);
  return createActor("t", loader, palette, { overhead: true, ...(labelLayer === undefined ? {} : { labelLayer }) });
}

const hasFilter = (n: Container): boolean => (Array.isArray(n.filters) ? n.filters.length > 0 : n.filters != null);

function filtered(c: Container): Container[] {
  const out: Container[] = [];
  const walk = (n: Container): void => {
    if (hasFilter(n)) out.push(n);
    for (const ch of n.children) walk(ch);
  };
  walk(c);
  return out;
}

function deep(root: Container): Container[] {
  return [root, ...root.children.flatMap((c) => deep(c))];
}

describe("头顶名字与血条按屏幕像素固定大小（P1 v0.1）", () => {
  it("界面系数只缩放头顶内容，不缩放身体；受击位移与后仰只作用于身体", () => {
    const a = make();
    a.setInfo("木桩", 50, 100);
    a.setUiScale(0.5);
    const overhead = deep(a.node).find((c) => c.label === "overhead");
    const body = deep(a.node).find((c) => c.label === "t.body");
    expect(overhead?.scale.x).toBeCloseTo(0.5, 9);
    expect(body?.scale.x).toBe(1);
    a.react(0, 3, -2, 0.1);
    expect(body?.position.x).toBe(3);
    expect(body?.position.y).toBe(-2);
    expect(body?.rotation).toBeCloseTo(0.1, 9);
    expect(a.node.position.x).toBe(0);
    expect(overhead?.position.x).toBe(0);
  });
});

describe("分层染色（w01 NPC 临时外观）", () => {
  // Flare 衣服底色是棕、藏青、暗红，乘色只能更暗：染色层改用“去色再乘目标色、按增益提亮”的颜色矩阵，白袍才能画白。
  it("setLayers 带染色时该层挂一个重染色滤镜，没给的层与之后换回不挂", () => {
    const a = make();
    const ids = [rid("CHR_FLAREMALE_DEFAULTFEET_SPRITE_V001"), rid("CHR_FLAREMALE_MAGEVEST_SPRITE_V001")];
    const filterCounts = (): number[] => deep(a.node).filter((c): c is Sprite => c instanceof Sprite && c.label === "layer").map((s) => (s.filters ?? []).length);
    a.setLayers(ids, [null, 0x336677]);
    expect(filterCounts()).toEqual([0, 1]);
    a.setLayers(ids);
    expect(filterCounts()).toEqual([0, 0]);
  });

  it("重染色矩阵：亮度乘目标色再乘增益，透明度不变", () => {
    const m = recolorMatrix(0xff8000, 2);
    const lum = [0.299, 0.587, 0.114];
    expect(m.slice(0, 3)).toEqual(lum.map((k) => k * 2));
    expect(m.slice(5, 8).map((v) => +v.toFixed(6))).toEqual(lum.map((k) => +((k * 2 * 0x80) / 255).toFixed(6)));
    expect(m.slice(10, 13)).toEqual([0, 0, 0]);
    expect(m.slice(15, 20)).toEqual([0, 0, 0, 1, 0]);
  });
});

describe("练功木桩按渲染配置画成矮木桩（P1-C19）", () => {
  const DUMMY = rid("MON_TESTDUMMY_DEFAULT_SPRITE_V001");
  const stakeOf = (a: ReturnType<typeof make>) => deep(a.node).find((c) => c.label === "stake");

  it("木桩资源：画程序化木桩，头顶内容与包围框按 1.2 米", () => {
    const a = make();
    a.setLayers([DUMMY]);
    a.pose(0, null);
    expect(stakeOf(a)?.visible).toBe(true);
    expect(a.heightPx).toBeCloseTo(1.2 * config.metreHeightPx, 6);
    const overhead = deep(a.node).find((c) => c.label === "overhead");
    expect(overhead?.y).toBeCloseTo(-1.2 * config.metreHeightPx, 6);
    expect(a.extentPx().heightPx).toBeCloseTo(1.2 * config.metreHeightPx, 6);
  });

  it("名字条错开：抬高量叠在头顶位置上，换精灵后仍保留；头顶占的高度（伤害数字起点用）跟着算进去", () => {
    const a = make();
    a.setLayers([DUMMY]);
    a.setOverheadLift(-20);
    const overhead = (): Container | undefined => deep(a.node).find((c) => c.label === "overhead");
    expect(overhead()?.y).toBeCloseTo(-1.2 * config.metreHeightPx - 20, 6);
    a.setLayers([DUMMY]);
    expect(overhead()?.y).toBeCloseTo(-1.2 * config.metreHeightPx - 20, 6);
    expect(a.overheadTopPx()).toBeCloseTo(1.2 * config.metreHeightPx + 20, 6);
  });

  it("首领名牌：按品阶额外抬高显示高度的 bossPlate.raiseMul 倍，与错开量叠加；换精灵后按新高度重算", () => {
    const a = make();
    a.setPlateRank(MonsterRank.REGION_BOSS);
    a.setLayers([DUMMY]);
    a.setOverheadLift(-20);
    const h = 1.2 * config.metreHeightPx;
    const raise = h * config.bossPlate.raiseMul;
    const overhead = (): Container | undefined => deep(a.node).find((c) => c.label === "overhead");
    expect(overhead()?.y).toBeCloseTo(-h - raise - 20, 6);
    expect(a.overheadTopPx()).toBeCloseTo(h + raise + 20, 6);
    a.setPlateRank(MonsterRank.ELITE);
    expect(overhead()?.y).toBeCloseTo(-h - 20, 6);
  });

  it("换回普通怪物：不画木桩，按人高", () => {
    const a = make();
    a.setLayers([DUMMY]);
    a.setLayers([rid("MON_M101_DEFAULT_SPRITE_V001")]);
    a.pose(0, null);
    expect(stakeOf(a)?.visible ?? false).toBe(false);
    expect(a.heightPx).toBeCloseTo(1.75 * config.metreHeightPx, 6);
  });
});

function contains(root: Container, target: Container | undefined): boolean {
  return root === target || root.children.some((c) => contains(c, target));
}

describe("受击闪白只作用于精灵本身", () => {
  it("闪白时：名字与血条不在任何带滤镜的容器里，容器本体不挂滤镜", () => {
    const a = make();
    a.setInfo("木桩", 50, 100);
    a.react(1, 0);
    expect(hasFilter(a.node)).toBe(false);
    const hit = filtered(a.node);
    expect(hit.length).toBeGreaterThan(0);
    const label = deep(a.node).find((c) => c instanceof Text);
    const bar = deep(a.node).find((c) => c.label === "hp-bar");
    expect(label).toBeDefined();
    expect(bar).toBeDefined();
    for (const h of hit) {
      expect(contains(h, label)).toBe(false);
      expect(contains(h, bar)).toBe(false);
    }
  });

  it("恢复：white 为 0 时所有滤镜清除", () => {
    const a = make();
    a.react(1, 0);
    a.react(0, 0);
    expect(filtered(a.node)).toHaveLength(0);
  });
});

describe("头顶名字条可隐藏（P1-C19 防重叠）", () => {
  it("setOverheadVisible 只隐藏名字与血条，身体照常显示", () => {
    const a = make();
    const overhead = a.node.children[a.node.children.length - 1] as Container;
    a.setOverheadVisible(false);
    expect(overhead.visible).toBe(false);
    expect(a.node.visible).toBe(true);
    a.setOverheadVisible(true);
    expect(overhead.visible).toBe(true);
  });
});

describe("序列帧图集的遮挡范围按实际身体框（P2-C21）", () => {
  const rect = [0, 0, 288, 256, 144, 228] as const;
  const sprite = (bodyBox?: LoadedSprite["bodyBox"]): LoadedSprite => ({
    file: { images: ["s"], actions: { stance: { image: 0, durationMs: 1000, loop: "looped", frames: [Array.from({ length: 8 }, () => rect)] } } },
    sheets: [],
    scale: 0.5,
    frameTexture: () => Texture.EMPTY,
    ...(bodyBox === undefined ? {} : { bodyBox }),
  });
  const actorWith = (s: LoadedSprite) => {
    const ready = { status: "ready", value: s, placeholder: false, entry: { id: rid("MON_M102_DEFAULT_SPRITE_V001"), type: "atlas", file: "x", width: 1, height: 1, placeholder: false, license: "x" } } as const;
    const loader: AssetLoader<LoadedSprite> = { get: () => Promise.resolve(ready), peek: () => ready, subscribe: () => () => undefined };
    const a = createActor("m", loader, palette, { overhead: false });
    a.setLayers([rid("MON_M102_DEFAULT_SPRITE_V001")]);
    a.pose(0, { x: 0, y: 1 });
    return a;
  };

  it("有身体框时用它（不含透明留白）", () => {
    const a = actorWith(sprite(() => ({ left: 100, top: 120, right: 188, bottom: 228 })));
    expect(a.extentPx()).toEqual({ halfWidthPx: 22, heightPx: 54 });
  });

  it("没有身体框（读不到像素）时退回整格", () => {
    expect(actorWith(sprite()).extentPx()).toEqual({ halfWidthPx: 72, heightPx: 114 });
  });
});

describe("头顶名字画在名字层（预警之上）", () => {
  it("给了名字层：头顶名字条挂到名字层上绘制，仍是角色节点的子级（跟着角色走、随角色隐藏）", () => {
    const layer = new RenderLayer();
    const a = make(layer);
    const overhead = a.node.children.find((c) => c.label === "overhead");
    expect(overhead).toBeDefined();
    expect(overhead?.parentRenderLayer).toBe(layer);
  });

  it("没给名字层：照旧随角色节点绘制", () => {
    const overhead = make().node.children.find((c) => c.label === "overhead");
    expect(overhead?.parentRenderLayer ?? null).toBeNull();
  });
});

// E01 裁定③：被硬控时人物略暗；与受击闪白叠加在同一个颜色矩阵里。
describe("人物颜色矩阵", () => {
  it("不闪白不变暗时是单位矩阵；变暗时 RGB 按比例缩小；闪白时向白色靠", () => {
    expect(tintMatrix(0, 0).slice(0, 5)).toEqual([1, 0, 0, 0, 0]);
    expect(tintMatrix(0, 0.3)[0]).toBeCloseTo(0.7, 9);
    expect(tintMatrix(0, 0.3)[4]).toBe(0);
    expect(tintMatrix(1, 0)[0]).toBe(0);
    expect(tintMatrix(1, 0)[4]).toBe(1);
    expect(tintMatrix(0.5, 0.3)[0]).toBeCloseTo(0.35, 9);
  });
});
