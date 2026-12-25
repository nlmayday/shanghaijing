import { describe, expect, it } from "vitest";
import { isNoteKey, stripJsonNotes } from "./strip-json-notes.ts";

// 配置 JSON 里的说明字段（note、xxxNote）只给人看，打包时去掉（世界分包预算，总指挥 2026-12-25）。
describe("打包时去掉配置 JSON 的说明字段", () => {
  it("认得 note、驼峰 xxxNote、下划线 xxx_note；别的键不动", () => {
    for (const k of ["note", "cameraNote", "promptNote", "drop_note"]) expect(isNoteKey(k), k).toBe(true);
    for (const k of ["notes_count", "noteworthy", "denote", "keynoteMs", "id"]) expect(isNoteKey(k), k).toBe(false);
  });

  it("逐层去掉说明字段（对象、数组里的对象都算），数值与顺序不变", () => {
    const src = JSON.stringify({ note: "说明", a: 1, camera: { cameraNote: "x", zoom: [1, 2] }, list: [{ note: "y", v: 3 }] });
    expect(JSON.parse(stripJsonNotes(src))).toEqual({ a: 1, camera: { zoom: [1, 2] }, list: [{ v: 3 }] });
  });

  it("顶层是数组或标量也能处理", () => {
    expect(JSON.parse(stripJsonNotes("[1,2]"))).toEqual([1, 2]);
    expect(JSON.parse(stripJsonNotes("3"))).toBe(3);
  });
});
