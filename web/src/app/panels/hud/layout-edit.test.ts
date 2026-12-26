// HUD 布局编辑（UI-SET-002 后一半，04_ux/02 §2、§5.1；总指挥 2026-12-26）：主要 HUD 块可拖动、可缩放，有预设与恢复默认，
// 吸附网格与屏幕边，不出安全边距、不进中央 60% 区域，四档分辨率下都不互相重叠；只存本机。
import { describe, expect, it } from "vitest";
import { HUD_LAYOUT, placeRects, type PlacedRect } from "./hud-layout";
import {
  EDIT_BLOCKS,
  EDIT_GRID,
  EDIT_MARGIN,
  EDIT_VIEWPORTS,
  HUD_PRESETS,
  SCALE_RANGE,
  blockBounds,
  editRects,
  layoutProblems,
  loadHudLayout,
  saveHudLayout,
  snapEdit,
  stepScale,
  type HudLayoutEdits,
} from "./layout-edit";

const placedOf = (edits: HudLayoutEdits, w: number, h: number): readonly PlacedRect[] => placeRects(editRects(edits), w, h);
const byId = (rects: readonly PlacedRect[], id: string): PlacedRect => {
  const r = rects.find((x) => x.id === id);
  if (r === undefined) throw new Error(id);
  return r;
};

describe("可编辑的 HUD 块", () => {
  it("任务追踪、聊天、小地图、技能栏、目标框五块；每块的格子锚点相同；聊天不缩放（尺寸用它自己的拖角）", () => {
    expect(EDIT_BLOCKS.map((b) => b.id)).toEqual(["quest-tracker", "chat", "minimap", "hotbar", "target"]);
    for (const b of EDIT_BLOCKS) {
      const anchors = new Set(b.members.map((id) => HUD_LAYOUT.find((r) => r.id === id)?.anchor));
      expect(anchors.size, b.id).toBe(1);
    }
    expect(EDIT_BLOCKS.find((b) => b.id === "chat")?.scalable).toBe(false);
    expect(EDIT_BLOCKS.find((b) => b.id === "hotbar")?.members).toContain("skill-1");
    expect(EDIT_BLOCKS.find((b) => b.id === "minimap")?.members).toContain("map-zoom-in");
  });

  it("四档分辨率：1280×720、1920×1080、2520×1080、2560×1440", () => {
    expect(EDIT_VIEWPORTS.map((v) => `${v.w}×${v.h}`)).toEqual(["1280×720", "1920×1080", "2520×1080", "2560×1440"]);
  });
});

describe("移动与缩放", () => {
  it("没有改动时与默认布局一样", () => {
    expect(editRects({})).toEqual(HUD_LAYOUT);
  });

  it("移动按屏幕方向：右上锚定的小地图一组整体左移、下移，相对位置不变", () => {
    const before = placedOf({}, 1920, 1080);
    const after = placedOf({ minimap: { dx: -40, dy: 16, scale: 1 } }, 1920, 1080);
    for (const id of ["minimap", "map-zoom-in", "map-name"]) {
      expect(byId(after, id).left - byId(before, id).left, id).toBe(-40);
      expect(byId(after, id).top - byId(before, id).top, id).toBe(16);
    }
    expect(byId(after, "chat")).toEqual(byId(before, "chat"));
  });

  it("底边锚定的块上移是 dy 为负", () => {
    const before = byId(placedOf({}, 1920, 1080), "chat");
    const after = byId(placedOf({ chat: { dx: 8, dy: -24, scale: 1 } }, 1920, 1080), "chat");
    expect([after.left - before.left, after.top - before.top]).toEqual([8, -24]);
  });

  it("缩放以块贴着的角为原点：左上锚定的目标框放大后左上角不动，宽高按比例", () => {
    const before = byId(placedOf({}, 1920, 1080), "target");
    const after = byId(placedOf({ target: { dx: 0, dy: 0, scale: 1.2 } }, 1920, 1080), "target");
    expect([after.left, after.top]).toEqual([before.left, before.top]);
    expect(after.right - after.left).toBeCloseTo((before.right - before.left) * 1.2);
  });

  it("技能栏缩放以底边中点为原点：整组外框底边不动、水平居中不变", () => {
    const b0 = blockBounds("hotbar", {}, 1920, 1080);
    const b1 = blockBounds("hotbar", { hotbar: { dx: 0, dy: 0, scale: 0.9 } }, 1920, 1080);
    expect(b1.bottom).toBeCloseTo(b0.bottom);
    expect((b1.left + b1.right) / 2).toBeCloseTo((b0.left + b0.right) / 2);
    expect(b1.right - b1.left).toBeCloseTo((b0.right - b0.left) * 0.9);
  });

  it("缩放按 0.05 一档，限制在范围内", () => {
    expect(SCALE_RANGE).toEqual({ min: 0.8, max: 1.25, step: 0.05 });
    expect(stepScale(1, 1)).toBeCloseTo(1.05);
    expect(stepScale(1.25, 1)).toBeCloseTo(1.25);
    expect(stepScale(0.8, -1)).toBeCloseTo(0.8);
  });
});

describe("合法性：四档分辨率都检查", () => {
  it("默认布局合法", () => {
    expect(layoutProblems({})).toEqual([]);
  });

  it("拖进中央 60% 区域不合法", () => {
    expect(layoutProblems({ minimap: { dx: -600, dy: 300, scale: 1 } }).some((p) => p.kind === "center")).toBe(true);
  });

  it("拖出安全边距不合法", () => {
    expect(layoutProblems({ target: { dx: 0, dy: -8, scale: 1 } }).some((p) => p.kind === "margin")).toBe(true);
    expect(EDIT_MARGIN).toBe(16);
  });

  it("压住别的块不合法：任务追踪下移压到聊天框", () => {
    const problems = layoutProblems({ "quest-tracker": { dx: 0, dy: 248, scale: 1 } });
    expect(problems.some((p) => p.kind === "overlap")).toBe(true);
  });

  it("在 1920 下不重叠、在 1280 下重叠也不合法：目标框右移到 1280 宽时压住小地图一组", () => {
    const edits = { target: { dx: 460, dy: 0, scale: 1 } };
    const at1920 = placedOf(edits, 1920, 1080);
    expect(byId(at1920, "target").right).toBeLessThan(byId(at1920, "map-zoom-in").left);
    expect(layoutProblems(edits).some((p) => p.kind === "overlap" && p.viewport === "1280×720")).toBe(true);
  });
});

describe("吸附", () => {
  it("位移吸附到网格", () => {
    expect(EDIT_GRID).toBe(8);
    expect(snapEdit("target", { dx: 13, dy: 2, scale: 1 }, {}, 1920, 1080)).toMatchObject({ dx: 16, dy: 0 });
  });

  it("靠近屏幕边（安全边距处）时贴上去", () => {
    const snapped = snapEdit("quest-tracker", { dx: 0, dy: 0, scale: 1 }, {}, 1920, 1080);
    expect(blockBounds("quest-tracker", { "quest-tracker": snapped }, 1920, 1080).left).toBe(EDIT_MARGIN);
    const nearRight = snapEdit("minimap", { dx: 5, dy: 0, scale: 1 }, {}, 1920, 1080);
    expect(1920 - blockBounds("minimap", { minimap: nearRight }, 1920, 1080).right).toBe(EDIT_MARGIN);
  });
});

describe("预设", () => {
  it("默认、紧凑、宽屏三个预设，默认就是没有改动", () => {
    expect(HUD_PRESETS.map((p) => p.id)).toEqual(["default", "compact", "wide"]);
    expect(HUD_PRESETS[0]?.edits).toEqual({});
  });

  it.each(HUD_PRESETS.map((p) => [p.id, p.edits] as const))("预设 %s 在四档分辨率下都合法", (_id, edits) => {
    expect(layoutProblems(edits)).toEqual([]);
  });

  it("紧凑缩小、宽屏放大技能栏与小地图", () => {
    const compact = HUD_PRESETS.find((p) => p.id === "compact")?.edits;
    const wide = HUD_PRESETS.find((p) => p.id === "wide")?.edits;
    expect(compact?.hotbar?.scale).toBeLessThan(1);
    expect(wide?.minimap?.scale).toBeGreaterThan(1);
  });
});

describe("只存本机", () => {
  const memory = (): Storage => {
    const m = new Map<string, string>();
    return { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v), removeItem: (k) => void m.delete(k), clear: () => m.clear(), key: () => null, length: 0 };
  };

  it("存了再读回来一样", () => {
    const s = memory();
    const edits: HudLayoutEdits = { minimap: { dx: -16, dy: 8, scale: 1.1 } };
    saveHudLayout(s, edits);
    expect(loadHudLayout(s)).toEqual(edits);
  });

  it("没存过、坏数据、不合法的布局都回到默认", () => {
    const s = memory();
    expect(loadHudLayout(s)).toEqual({});
    s.setItem("shj.hud-layout.v1", "{oops");
    expect(loadHudLayout(s)).toEqual({});
    s.setItem("shj.hud-layout.v1", JSON.stringify({ minimap: { dx: -600, dy: 300, scale: 1 } }));
    expect(loadHudLayout(s)).toEqual({});
    s.setItem("shj.hud-layout.v1", JSON.stringify({ minimap: { dx: "x", dy: 0, scale: 1 }, bogus: { dx: 0, dy: 0, scale: 1 } }));
    expect(loadHudLayout(s)).toEqual({});
  });

  it("存储不可用时不抛错", () => {
    const broken = { ...memory(), getItem: () => { throw new Error("denied"); }, setItem: () => { throw new Error("denied"); } } as Storage;
    expect(loadHudLayout(broken)).toEqual({});
    expect(() => saveHudLayout(broken, {})).not.toThrow();
  });
});
