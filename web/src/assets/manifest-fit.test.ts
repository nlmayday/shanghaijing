// 地标图的摆放规格 fit 随资源清单下发（assets.md §9，后端 23aa4de8）：可选字段，格式不对整份拒绝（与 frames 同规则）。
import { describe, expect, it } from "vitest";
import { parseManifest } from "./manifest";

const FIT = { srcSizePx: [1536, 1024], anchorPx: [768, 880], srcPxPerM: 96, shadowRadiiM: [4.6, 3.5] };
const lm = (fit?: unknown) => ({ id: "ENV_W01MOONSHRINE_DEFAULT_LANDMARK_V001", type: "landmark", file: "l/a.webp", width: 768, height: 512, placeholder: false, license: "X", ...(fit === undefined ? {} : { fit }) });
const parse = (fit?: unknown) => parseManifest({ version: 1, entries: [lm(fit)] }).entries.get("ENV_W01MOONSHRINE_DEFAULT_LANDMARK_V001" as never);

describe("清单条目的 fit", () => {
  it("有就原样读出；shadowAlpha 可选", () => {
    expect(parse(FIT)?.fit).toEqual(FIT);
    expect(parse({ ...FIT, shadowAlpha: 0.2 })?.fit?.shadowAlpha).toBe(0.2);
  });

  it("没有就是 undefined（旧清单照旧）", () => {
    expect(parse()?.fit).toBeUndefined();
  });

  it("格式不对整份拒绝", () => {
    for (const bad of [{ ...FIT, srcSizePx: [1] }, { ...FIT, anchorPx: "x" }, { ...FIT, srcPxPerM: 0 }, { ...FIT, shadowRadiiM: [1, -1] }, { ...FIT, shadowAlpha: 2 }, "fit"]) {
      expect(() => parse(bad)).toThrow(/fit/u);
    }
  });
});
