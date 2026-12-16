// 聊天框调尺寸（窗口规格 9）：最小 300×120；最大不超过屏宽 40%、屏高 50%，且不盖住快捷栏；按角色存本地；窗口缩小时收回合法范围。
import { describe, expect, it } from "vitest";
import { HUD_LAYOUT, placeRects } from "./hud-layout";
import { CHAT_MIN, chatBounds, clampChatSize, createChatSizeStore, resizeChat } from "./chat-size";

const dockLeft = (w: number, h: number): number => placeRects(HUD_LAYOUT, w, h).find((r) => r.id === "skill-dock")?.left ?? 0;
const chatLeft = (w: number, h: number): number => placeRects(HUD_LAYOUT, w, h).find((r) => r.id === "chat")?.left ?? 0;

function memoryStorage(): Storage {
  const m = new Map<string, string>();
  return { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v), removeItem: (k) => void m.delete(k), clear: () => m.clear(), key: () => null, get length() { return m.size; } };
}

describe("聊天框尺寸范围", () => {
  it.each([
    [1920, 1080],
    [1280, 720],
  ])("%i×%i：最大宽不超过屏宽 40%%、右缘不进快捷栏底座；最大高不超过屏高 50%%", (w, h) => {
    const b = chatBounds({ width: w, height: h });
    expect(b.maxW).toBeLessThanOrEqual(w * 0.4);
    expect(chatLeft(w, h) + b.maxW).toBeLessThanOrEqual(dockLeft(w, h));
    expect(b.maxH).toBeLessThanOrEqual(h * 0.5);
    expect(b.maxW).toBeGreaterThanOrEqual(CHAT_MIN.w);
  });

  it("夹到最小 300×120 与最大之间", () => {
    const view = { width: 1920, height: 1080 };
    expect(clampChatSize({ w: 10, h: 10 }, view)).toEqual(CHAT_MIN);
    const b = chatBounds(view);
    expect(clampChatSize({ w: 5000, h: 5000 }, view)).toEqual({ w: b.maxW, h: b.maxH });
  });

  it("拖上边只改高（往上拖变高），拖右边只改宽，拖右上角两者都改；结果夹在范围内", () => {
    const view = { width: 1920, height: 1080 };
    const start = { w: 360, h: 160 };
    expect(resizeChat(start, "top", { dx: 50, dy: -40 }, view)).toEqual({ w: 360, h: 200 });
    expect(resizeChat(start, "right", { dx: 50, dy: -40 }, view)).toEqual({ w: 410, h: 160 });
    expect(resizeChat(start, "corner", { dx: 50, dy: -40 }, view)).toEqual({ w: 410, h: 200 });
    expect(resizeChat(start, "corner", { dx: -500, dy: 500 }, view)).toEqual(CHAT_MIN);
  });
});

describe("按角色存本地", () => {
  it("存了重新读出来还在；别的角色读不到", () => {
    const storage = memoryStorage();
    createChatSizeStore(storage, "r1").save({ w: 420, h: 240 });
    expect(createChatSizeStore(storage, "r1").load()).toEqual({ w: 420, h: 240 });
    expect(createChatSizeStore(storage, "r2").load()).toBeNull();
  });

  it("内容损坏或存储不可用时返回 null，不抛错", () => {
    const storage = memoryStorage();
    storage.setItem("shj.chat-size.r1", "{oops");
    expect(createChatSizeStore(storage, "r1").load()).toBeNull();
    storage.setItem("shj.chat-size.r1", JSON.stringify({ w: "x", h: 3 }));
    expect(createChatSizeStore(storage, "r1").load()).toBeNull();
    expect(createChatSizeStore(null, "r1").load()).toBeNull();
    expect(() => createChatSizeStore(null, "r1").save({ w: 400, h: 200 })).not.toThrow();
  });
});
