// @vitest-environment jsdom
import { type Container, Text, Texture } from "pixi.js";
import { describe, expect, it } from "vitest";
import { createAssetLoader, type AssetLoader } from "../../assets/loader";
import { rid } from "../../assets/manifest";
import config from "../render-config.json";
import type { LoadedSprite } from "../sprites/sprite-loader";
import { createActor } from "./actor";
import { PALETTE_KEYS, type Palette } from "./palette";

// jsdom 没有画布实现：滤镜构造只探测精度，返回 null 即可，避免“未实现”噪声。
HTMLCanvasElement.prototype.getContext = (() => null) as never;

const palette = Object.fromEntries(PALETTE_KEYS.map((k, i) => [k, 0x111111 * ((i % 14) + 1)])) as Palette;

function make() {
  const loader = createAssetLoader<LoadedSprite>({
    manifest: {},
    load: () => Promise.reject(new Error("none")),
    loadManifest: () => new Promise(() => undefined),
    report: () => undefined,
  } as never);
  return createActor("t", loader, palette, { overhead: true });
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
