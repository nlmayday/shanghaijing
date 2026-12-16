import { inflateSync } from "node:zlib";
import { describe, expect, it } from "vitest";
import { CATEGORY_SPECS, categoryOf, parseResourceId } from "./resource-id.ts";
import { renderPlaceholder } from "./placeholder.ts";

/** Decodes the 8-bit RGBA, filter-0 PNGs that encodePng writes. */
function decode(png: Buffer): { width: number; height: number; pixel: (x: number, y: number) => number[] } {
  expect(png.subarray(0, 8)).toEqual(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]));
  let off = 8;
  let width = 0;
  let height = 0;
  const idat: Buffer[] = [];
  while (off < png.length) {
    const len = png.readUInt32BE(off);
    const type = png.toString("ascii", off + 4, off + 8);
    const data = png.subarray(off + 8, off + 8 + len);
    if (type === "IHDR") {
      width = data.readUInt32BE(0);
      height = data.readUInt32BE(4);
    }
    if (type === "IDAT") idat.push(data);
    off += 12 + len;
  }
  const raw = inflateSync(Buffer.concat(idat));
  const stride = width * 4 + 1;
  return {
    width,
    height,
    pixel: (x, y) => {
      const i = y * stride + 1 + x * 4;
      return [raw[i]!, raw[i + 1]!, raw[i + 2]!, raw[i + 3]!];
    },
  };
}

function colors(png: Buffer): Map<string, number> {
  const img = decode(png);
  const seen = new Map<string, number>();
  for (let y = 0; y < img.height; y += 2) {
    for (let x = 0; x < img.width; x += 2) {
      const key = img.pixel(x, y).join(",");
      seen.set(key, (seen.get(key) ?? 0) + 1);
    }
  }
  return seen;
}

describe("resource IDs", () => {
  it("parses the 03_content/13 §2 naming", () => {
    expect(parseResourceId("SKL_QMJA1_DEFAULT_ICON_V001")).toEqual({
      id: "SKL_QMJA1_DEFAULT_ICON_V001",
      domain: "SKL",
      object: "QMJA1",
      variant: "DEFAULT",
      assetType: "ICON",
      version: 1,
    });
    expect(parseResourceId("skl_qmja1_default_icon_v001")).toBeNull();
    expect(parseResourceId("SKL_QMJA1_ICON_V001")).toBeNull();
    expect(parseResourceId("XYZ_A_B_ICON_V001")).toBeNull();
  });

  it("puts every asset type in a category with a size", () => {
    const id = parseResourceId("EQP_EQHSWPNQM_DEFAULT_ICON_V001")!;
    expect(categoryOf(id)).toBe("EQP_ICON");
    for (const spec of Object.values(CATEGORY_SPECS)) {
      expect(spec.width).toBeGreaterThan(0);
      expect(spec.height).toBeGreaterThan(0);
    }
  });
});

describe("renderPlaceholder", () => {
  it("is byte-for-byte the same for the same ID", () => {
    const a = renderPlaceholder(parseResourceId("SKL_QMJA1_DEFAULT_ICON_V001")!);
    const b = renderPlaceholder(parseResourceId("SKL_QMJA1_DEFAULT_ICON_V001")!);
    expect(Buffer.compare(a.png, b.png)).toBe(0);
  });

  it("has the size of its category", () => {
    const icon = renderPlaceholder(parseResourceId("SOL_QIONGQI_DEFAULT_ICON_V001")!);
    expect([icon.width, icon.height]).toEqual([CATEGORY_SPECS.ICON.width, CATEGORY_SPECS.ICON.height]);
    const img = decode(icon.png);
    expect([img.width, img.height]).toEqual([icon.width, icon.height]);
    const portrait = renderPlaceholder(parseResourceId("CHR_NPCBS01_DEFAULT_PORTRAIT_V001")!);
    expect([portrait.width, portrait.height]).toEqual([CATEGORY_SPECS.PORTRAIT.width, CATEGORY_SPECS.PORTRAIT.height]);
  });

  it("knows the NPC half-body BUST type (P2-E06): parses, sized 1024x1536, own shade", () => {
    const id = parseResourceId("CHR_NPC_QH01_BUST_V001");
    expect(id?.assetType).toBe("BUST");
    const bust = renderPlaceholder(id!);
    expect([bust.width, bust.height]).toEqual([CATEGORY_SPECS.BUST.width, CATEGORY_SPECS.BUST.height]);
    const portrait = decode(renderPlaceholder(parseResourceId("CHR_NPC_QH01_PORTRAIT_V001")!).png);
    expect(decode(bust.png).pixel(1, 1)).not.toEqual(portrait.pixel(1, 1));
  });

  it("uses one background colour per category", () => {
    const a = decode(renderPlaceholder(parseResourceId("SKL_QMJA1_DEFAULT_ICON_V001")!).png);
    const b = decode(renderPlaceholder(parseResourceId("SKL_BCDD2_DEFAULT_ICON_V001")!).png);
    const c = decode(renderPlaceholder(parseResourceId("EQP_EQHSWRIST_DEFAULT_ICON_V001")!).png);
    expect(a.pixel(1, 1)).toEqual(b.pixel(1, 1));
    expect(a.pixel(1, 1)).not.toEqual(c.pixel(1, 1));
  });

  it("draws the ID as text: two colours, and different IDs give different pictures", () => {
    const one = renderPlaceholder(parseResourceId("SKL_QMJA1_DEFAULT_ICON_V001")!);
    const two = renderPlaceholder(parseResourceId("SKL_QMJA2_DEFAULT_ICON_V001")!);
    const found = colors(one.png);
    expect(found.size).toBeGreaterThanOrEqual(2);
    const [background, text] = [...found.entries()].sort((x, y) => y[1] - x[1]);
    expect(text![1]).toBeGreaterThan(200); // enough glyph pixels to read
    expect(background![1]).toBeGreaterThan(text![1]);
    expect(Buffer.compare(one.png, two.png)).not.toBe(0);
  });

  it("keeps the text inside the picture for the longest IDs", () => {
    const long = renderPlaceholder(parseResourceId("ENV_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123_ABCDEFGHIJKLMNOP_LANDMARK_V999")!);
    expect(long.lines.length).toBeGreaterThan(1);
    expect(long.textBox.right).toBeLessThanOrEqual(long.width);
    expect(long.textBox.bottom).toBeLessThanOrEqual(long.height);
  });
});
