import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { applyCellTint, type CellTint, decodePng } from "./cell-tint.ts";
import { packResource } from "./pack.ts";
import { encodePng } from "./png.ts";
import { parseResourceId } from "./resource-id.ts";
import { loadPipeline, parsePipeline } from "./webp.ts";

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");
const BASE = "profiles: {p: {max_edge: 64, mode: lossy, quality: 80}}\nasset_types: {ATLAS: p}\n";

/** A 2×2-cell RGB image, cell 4 px, every pixel the same grey. */
function grid(value: number): Buffer {
  const rgba = new Uint8Array(8 * 8 * 4);
  for (let i = 0; i < rgba.length; i += 4) rgba.set([value, value, value, 255], i);
  return encodePng(8, 8, rgba, 3);
}

const tint = (cells: CellTint["cells"]): CellTint => ({ id: "ENV_TEST_MARSH_ATLAS_V001", cellPx: 4, gain: [2, 1.5, 1], lift: [0, 10, 5], reason: "测试", cells });

describe("图集按格调色（cell_tints）", () => {
  it("整格按 输出 = 原值 × gain + lift 调，别的格原样", () => {
    const out = decodePng(applyCellTint(grid(40), tint([{ col: 1, row: 0, part: "all" }])));
    expect(out.channels).toBe(3);
    expect(out.pixel(5, 1)).toEqual([80, 70, 45]);
    expect(out.pixel(1, 1)).toEqual([40, 40, 40]);
    expect(out.pixel(5, 5)).toEqual([40, 40, 40]);
  });

  it("过渡格只调一半：bottom 时上 25% 不动、下 25% 全调，中段按行线性过渡", () => {
    const out = decodePng(applyCellTint(grid(40), tint([{ col: 0, row: 1, part: "bottom" }])));
    expect(out.pixel(0, 4)).toEqual([40, 40, 40]);
    expect(out.pixel(0, 7)).toEqual([80, 70, 45]);
    const mid = out.pixel(0, 6)[0]!;
    expect(mid).toBeGreaterThan(40);
    expect(mid).toBeLessThanOrEqual(80);
  });

  it("top 与 bottom 对称；超出 0-255 截断", () => {
    const strong: CellTint = { ...tint([{ col: 0, row: 0, part: "top" }]), gain: [10, 10, 10], lift: [0, 0, 0] };
    const out = decodePng(applyCellTint(grid(40), strong));
    expect(out.pixel(0, 0)).toEqual([255, 255, 255]);
    expect(out.pixel(0, 3)).toEqual([40, 40, 40]);
  });

  it("管线配置读 cell_tints，写错时报错", () => {
    const ok = parsePipeline(`${BASE}cell_tints:\n  - {id: ENV_TEST_MARSH_ATLAS_V001, cell_px: 4, gain: [2, 1.5, 1], lift: [0, 10, 5], reason: 测试, cells: [[1, 0, all], [0, 1, bottom]]}\n`, "t.yaml");
    expect(ok.cellTints).toEqual([tint([{ col: 1, row: 0, part: "all" }, { col: 0, row: 1, part: "bottom" }])]);
    expect(parsePipeline(BASE, "t.yaml").cellTints).toEqual([]);
    expect(() => parsePipeline(`${BASE}cell_tints:\n  - {id: ENV_TEST_MARSH_ATLAS_V001, cell_px: 4, gain: [2, 1.5, 1], lift: [0, 10, 5], reason: 测试, cells: [[1, 0, left]]}\n`, "t.yaml")).toThrow(/part/);
    expect(() => parsePipeline(`${BASE}cell_tints:\n  - {id: ENV_TEST_MARSH_ATLAS_V001, cell_px: 4, gain: [2, 1.5], lift: [0, 10, 5], reason: 测试, cells: [[1, 0, all]]}\n`, "t.yaml")).toThrow(/gain/);
    expect(() => parsePipeline(`${BASE}cell_tints:\n  - {id: ENV_TEST_MARSH_ATLAS_V001, cell_px: 4, gain: [2, 1.5, 1], lift: [0, 10, 5], reason: "", cells: [[1, 0, all]]}\n`, "t.yaml")).toThrow(/reason/);
  });

  it("格子超出图外时报错，不悄悄跳过", () => {
    expect(() => applyCellTint(grid(40), tint([{ col: 2, row: 0, part: "all" }]))).toThrow(/超出/);
  });

  it("仓库配置：黑水泽图集只调带 bank 的格（bank、dry>bank 下半、mud>bank 下半、bank>浅水 上半），往夯土色提亮（总指挥 2026-12-18）", () => {
    const pipe = loadPipeline(join(repoRoot, "data", "assets", "pipeline.yaml"));
    const marsh = pipe.cellTints.find((t) => t.id === "ENV_W02_MARSH_ATLAS_V001");
    expect(marsh?.cellPx).toBe(512);
    expect(marsh?.cells).toEqual([
      { col: 2, row: 0, part: "all" },
      { col: 4, row: 1, part: "bottom" },
      { col: 0, row: 2, part: "bottom" },
      { col: 2, row: 2, part: "top" },
    ]);
    // 原 bank 均色约 (40,34,30)；调后要落在 mud (49,41,34) 与 dry (120,101,80) 之间。
    const after = [40, 34, 30].map((v, i) => v * marsh!.gain[i]! + marsh!.lift[i]!);
    [49, 41, 34].forEach((lo, i) => expect(after[i]).toBeGreaterThan(lo));
    [120, 101, 80].forEach((hi, i) => expect(after[i]).toBeLessThan(hi));
  });

  it("只调正式原图：占位图与皮肤不调（占位图尺寸与格子表无关）", () => {
    const pipeline = parsePipeline(`profiles: {p: {max_edge: 64, mode: lossless, quality: 80}}\nasset_types: {ATLAS: p}\ncell_tints:\n  - {id: ENV_TEST_MARSH_ATLAS_V001, cell_px: 4, gain: [2, 1.5, 1], lift: [0, 10, 5], reason: 测试, cells: [[1, 0, all], [2, 0, all]]}\n`, "t.yaml");
    const out = mkdtempSync(join(tmpdir(), "tint-"));
    try {
      const id = parseResourceId("ENV_TEST_MARSH_ATLAS_V001")!;
      // 8 像素宽只有两列格子，[2, 0] 在图外：调了就会报错。
      const base = { id, outDir: out, prefix: "", png: grid(40), table: null, pipeline };
      expect(() => packResource({ ...base, finalArt: true })).toThrow(/超出/);
      const plain = packResource({ ...base, prefix: "skins/x/" });
      expect(readFileSync(join(out, plain.file)).length).toBeGreaterThan(0);
    } finally {
      rmSync(out, { recursive: true, force: true });
    }
  });
});
