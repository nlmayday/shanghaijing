// 贴墙滑测试向量（服务端 server/internal/rules/geom/testdata/slide_vectors.json，前后端共用的合同）。
// 每个用例：p = from_um；每帧 p = slide(p, p + step_um)；want_um[i] 是第 i 帧之后的精确位置。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import type { Edge } from "./bake-types";
import { slide, type IntPt } from "./slide";

type XY = readonly [number, number];

interface VectorCase {
  readonly name: string;
  readonly size_mm: XY;
  readonly blockers: readonly (readonly XY[])[] | null;
  readonly from_um: XY;
  readonly step_um: XY;
  readonly frames: number;
  readonly want_um: readonly XY[];
}

interface VectorFile {
  readonly skin_um: number;
  readonly max_contacts: number;
  readonly cases: readonly VectorCase[];
}

const url = new URL("../../../../server/internal/rules/geom/testdata/slide_vectors.json", import.meta.url);
const file = JSON.parse(readFileSync(fileURLToPath(url), "utf8")) as VectorFile;

/** 每个阻挡多边形的边按顺序首尾相接（向量文件 format 第 2 条）。 */
function edgesOf(blockers: VectorCase["blockers"]): Edge[] {
  const out: Edge[] = [];
  for (const poly of blockers ?? []) {
    poly.forEach((a, i) => {
      const b = poly[(i + 1) % poly.length] as XY;
      out.push([a[0], a[1], b[0], b[1]]);
    });
  }
  return out;
}

function run(c: VectorCase): XY[] {
  const walls = edgesOf(c.blockers);
  const size: IntPt = { x: c.size_mm[0], y: c.size_mm[1] };
  let p: IntPt = { x: c.from_um[0], y: c.from_um[1] };
  const out: XY[] = [];
  for (let i = 0; i < c.frames; i += 1) {
    p = slide(p, { x: p.x + c.step_um[0], y: p.y + c.step_um[1] }, size, walls);
    out.push([p.x, p.y]);
  }
  return out;
}

describe("贴墙滑测试向量（与 rules/geom.Slide 逐位一致）", () => {
  it("向量文件的常数与本实现一致", () => {
    expect(file.skin_um).toBe(1500);
    expect(file.max_contacts).toBe(4);
    expect(file.cases.length).toBeGreaterThan(40);
  });

  for (const c of file.cases) {
    it(c.name, () => {
      const got = run(c);
      expect(got).toHaveLength(c.want_um.length);
      for (let i = 0; i < got.length; i += 1) {
        expect(got[i], `${c.name} 第 ${i} 帧`).toEqual(c.want_um[i]);
      }
    });
  }
});
