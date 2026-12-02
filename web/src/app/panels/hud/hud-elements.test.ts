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

/**
 * 待 schema 更新的元素（总指挥 2026-12-02 裁决：聊天框与经验条先进客户端白名单，后端在教学 schema 的枚举里补上）。
 * schema 更新后删掉这个集合，上面的一一对应检查恢复成严格相等。
 */
const PENDING_SCHEMA = ["chat", "exp"];

describe("HUD 元素 ID 与教学配置 Schema 一致", () => {
  it("客户端 hud-elements.ts 与 tutorial_steps.schema.yaml 的 hud_elements 枚举一一对应（待 schema 更新的除外）", () => {
    const fromSchema = schemaEnum();
    expect(fromSchema.length).toBeGreaterThan(0);
    const pending = PENDING_SCHEMA.filter((e) => !fromSchema.includes(e));
    expect([...HUD_ELEMENTS].sort()).toEqual([...fromSchema, ...pending].sort());
  });

  it("待 schema 更新的集合正好是聊天框与经验条，且都已在客户端白名单里", () => {
    expect([...PENDING_SCHEMA].sort()).toEqual(["chat", "exp"]);
    for (const e of PENDING_SCHEMA) expect(HUD_ELEMENTS as readonly string[]).toContain(e);
  });
});
