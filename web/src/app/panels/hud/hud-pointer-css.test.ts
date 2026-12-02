import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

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

  it("格内触摸不触发浏览器平移缩放（触屏拖动不被页面吃掉，也不落到世界层）", () => {
    expect(rule(".hud__slot") ?? "").toMatch(/touch-action\s*:\s*none\s*;/u);
  });
});

describe("增益图标尺寸（固定像素，mir3 比例下自身框 78 高）", () => {
  const pc = readFileSync(fileURLToPath(new URL("./hud-pc.css", import.meta.url)), "utf8");
  const tokens = readFileSync(fileURLToPath(new URL("../../../styles/tokens.css", import.meta.url)), "utf8");
  it("自身框增益一排的图标边长取 --hud-buff（16 像素）", () => {
    const body = /\.hud-buffs \.hud-status\s*\{([^}]*)\}/u.exec(pc)?.[1] ?? "";
    expect(body).toMatch(/width:\s*var\(--hud-buff\)/u);
    expect(body).toMatch(/height:\s*var\(--hud-buff\)/u);
    expect(tokens).toMatch(/--hud-buff:\s*16px;/u);
  });
});
