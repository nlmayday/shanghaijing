import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { HUD_ELEMENTS } from "./hud-elements";

// 教学每步可见的 HUD 元素由服务端随步骤下发（TutorialStep.hud_elements），取值是配置 Schema 里封闭的枚举。
// 客户端的元素 ID 必须与它一一对应，否则服务端放出的元素客户端不认识，或客户端的元素教学里永远放不出来（总指挥 2026-12-02）。
const schema = readFileSync(fileURLToPath(new URL("../../../../../data/schema/quest/tutorial_steps.schema.yaml", import.meta.url)), "utf8");

function schemaEnum(): readonly string[] {
  const block = /hud_elements:[\s\S]*?enum:\s*\[([^\]]*)\]/u.exec(schema)?.[1] ?? "";
  return block
    .split(",")
    .map((s) => s.trim())
    .filter((s) => s.length > 0);
}

describe("HUD 元素 ID 与教学配置 Schema 一致", () => {
  // 后端已在 schema 枚举里补上 chat、exp（2026-12-08），一一对应恢复成严格相等。
  it("客户端 hud-elements.ts 与 tutorial_steps.schema.yaml 的 hud_elements 枚举一一对应", () => {
    const fromSchema = schemaEnum();
    expect(fromSchema.length).toBeGreaterThan(0);
    expect([...HUD_ELEMENTS].sort()).toEqual([...fromSchema].sort());
  });

  it("聊天框与经验条在 schema 枚举里", () => {
    expect(schemaEnum()).toEqual(expect.arrayContaining(["chat", "exp"]));
  });
});
