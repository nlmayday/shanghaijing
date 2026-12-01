// @vitest-environment jsdom
import { type Container, Text } from "pixi.js";
import { describe, expect, it } from "vitest";
import { createAssetLoader } from "../../assets/loader";
import type { LoadedSprite } from "../sprites/sprite-loader";
import { createActor } from "./actor";
import { PALETTE_KEYS, type Palette } from "./palette";

// jsdom 没有画布实现：滤镜构造只探测精度，返回 null 即可，避免“未实现”噪声。
HTMLCanvasElement.prototype.getContext = (() => null) as never;

const palette = Object.fromEntries(PALETTE_KEYS.map((k, i) => [k, 0x111111 * ((i % 14) + 1)])) as Palette;

function make() {
  const loader = createAssetLoader<LoadedSprite>({ manifest: {}, load: () => Promise.reject(new Error("none")), report: () => undefined } as never);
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
    const label = a.node.children.find((c) => c instanceof Text);
    const bar = a.node.children.find((c) => c.label === "hp-bar");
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
