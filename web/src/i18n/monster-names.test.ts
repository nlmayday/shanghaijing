// 怪物名：配置表 monster_templates.yaml 里每个 display_name_key 在客户端文案表里都有（用户试玩：头顶与目标框显示了键名原文）。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { hasHudCopy } from "./hud";

const yaml = readFileSync(fileURLToPath(new URL("../../../data/config/monster/monster_templates.yaml", import.meta.url)), "utf8");
const keys = [...yaml.matchAll(/display_name_key:\s*(\S+)/gu)].map((m) => m[1] as string);

describe("怪物名文案", () => {
  it("配置里有怪物", () => {
    expect(keys.length).toBeGreaterThan(8);
  });

  it("每个怪物模板的名字键都有文案", () => {
    const missing = keys.filter((k) => !hasHudCopy(k));
    expect(missing).toEqual([]);
  });
});
