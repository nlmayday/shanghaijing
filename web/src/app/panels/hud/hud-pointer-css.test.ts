import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { BOSS_LOW_CLEAR_PX, STATUS_ICON_MAX_PX, TARGET_STATUS_ICON_MAX_PX } from "./hud-layout";

// 用户第二轮试玩：点小地图、目标框会被当成点地，角色往那里走。HUD 容器整体 pointer-events: none（空白处让给世界层），
// 所以每一格（小地图、目标框、自身状态、技能区、网络与设置、目标切换）必须重新拦住指针与触摸，
// 不让事件落到下面的世界画布；只有不显示时的技能取消区（data-active="false"）放行。
// jsdom 不做命中测试，这里锁住样式规则；真实命中由 e2e 的 world-hud.spec.ts 在浏览器里点每一格验证。
const css = readFileSync(fileURLToPath(new URL("./hud.css", import.meta.url)), "utf8");

function rule(selector: string): string | null {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&");
  const m = new RegExp(`(?:^|\\n)${escaped}\\s*\\{([^}]*)\\}`, "u").exec(css);
  return m === null ? null : (m[1] ?? "");
}

function pointerEvents(selector: string): string | null {
  const body = rule(selector);
  if (body === null) return null;
  const m = /pointer-events\s*:\s*([^;]+);/u.exec(body);
  return m === null ? null : (m[1] ?? "").trim();
}

describe("HUD 拦住指针，不穿透到世界层", () => {
  it("HUD 容器空白处放行（世界层照常点地）", () => {
    expect(pointerEvents(".hud")).toBe("none");
  });

  it("每一格都拦住指针与触摸", () => {
    expect(pointerEvents(".hud__slot")).toBe("auto");
  });

  it("不显示的格（技能取消区空闲时）放行", () => {
    expect(pointerEvents('.hud__slot[data-active="false"]')).toBe("none");
  });

  it("空处放行的格（状态图标两行格，总指挥 2026-12-29）：格子放行，图标本身拦住（悬停提示）", () => {
    expect(pointerEvents('.hud__slot[data-pass="through"]')).toBe("none");
    expect(pointerEvents('.hud__slot[data-pass="through"] .hud-status')).toBe("auto");
  });

  it("格内触摸不触发浏览器平移缩放（触屏拖动不被页面吃掉，也不落到世界层）", () => {
    expect(rule(".hud__slot") ?? "").toMatch(/touch-action\s*:\s*none\s*;/u);
  });
});

describe("状态图标尺寸（总指挥 2026-12-29：1920 下 24–28 像素，1280 按比例缩小、不小于 20）", () => {
  const pc = readFileSync(fileURLToPath(new URL("./hud-pc.css", import.meta.url)), "utf8");
  const tokens = readFileSync(fileURLToPath(new URL("../../../styles/tokens.css", import.meta.url)), "utf8");
  it("自身框下状态图标的边长取 --hud-buff：随视口宽缩放，下限 20、上限与布局格的最大图标同值", () => {
    const body = /\.hud-buffs \.hud-status\s*\{([^}]*)\}/u.exec(pc)?.[1] ?? "";
    expect(body).toMatch(/width:\s*var\(--hud-buff\)/u);
    expect(body).toMatch(/height:\s*var\(--hud-buff\)/u);
    const m = /--hud-buff:\s*clamp\((\d+)px,\s*([\d.]+)vw,\s*(\d+)px\);/u.exec(tokens);
    expect(m).not.toBeNull();
    const [min, vw, max] = [Number(m?.[1]), Number(m?.[2]), Number(m?.[3])];
    expect(min).toBe(20);
    expect(max).toBe(STATUS_ICON_MAX_PX);
    expect(Math.min(max, (1920 * vw) / 100)).toBeGreaterThanOrEqual(24);
    expect(Math.max(min, Math.min(max, (1280 * vw) / 100))).toBeLessThan(Math.min(max, (1920 * vw) / 100));
  });

  it("目标状态图标取 --hud-buff-target：比自身小一档，下限 18、上限与布局格同值（1920 下 22）", () => {
    const body = /\.hud-target-buffs \.hud-status\s*\{([^}]*)\}/u.exec(pc)?.[1] ?? "";
    expect(body).toMatch(/width:\s*var\(--hud-buff-target\)/u);
    expect(body).toMatch(/height:\s*var\(--hud-buff-target\)/u);
    const m = /--hud-buff-target:\s*clamp\((\d+)px,\s*([\d.]+)vw,\s*(\d+)px\);/u.exec(tokens);
    expect(m).not.toBeNull();
    const [min, vw, max] = [Number(m?.[1]), Number(m?.[2]), Number(m?.[3])];
    expect(min).toBe(18);
    expect(max).toBe(TARGET_STATUS_ICON_MAX_PX);
    expect(Math.min(max, (1920 * vw) / 100)).toBeGreaterThanOrEqual(22);
  });

  it("首领条下移时世界提示让到 --hud-boss-clear 以下（与布局同值）", () => {
    const world = readFileSync(fileURLToPath(new URL("../../../world/world.css", import.meta.url)), "utf8");
    expect(world).toMatch(/\.world:has\(\[data-boss-low="true"\]\) \.world__notice\s*\{[^}]*top:\s*max\(22%,\s*var\(--hud-boss-clear\)\)/u);
    expect(tokens).toMatch(new RegExp(`--hud-boss-clear:\\s*${BOSS_LOW_CLEAR_PX}px;`, "u"));
  });
});
