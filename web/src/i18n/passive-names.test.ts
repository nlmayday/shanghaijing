// 功法被动效果名（P2-C06，总指挥 2026-12-26）：manuals.yaml 每个被动节点引用的效果，在客户端文案表里都有名字
// （键为 effects.yaml 的 display_name_key：loc.effect.<effect_id>.name）。功法页靠它显示被动，缺了只能显示“某节点被动加成”。
// 设计（02_requirements/04 §5.3–§8.3）只写了效果、没起名字，文案按效果写短句，不写数值（数值在配置，服务端还没下发）。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { hasCopy, lookupCopy } from "./index";

const read = (path: string): string => readFileSync(fileURLToPath(new URL(`../../../data/config/skill/${path}`, import.meta.url)), "utf8");
const passiveIds = [...read("manuals.yaml").matchAll(/effect_ids:\s*\[([^\]]*)\]/gu)].flatMap((m) => (m[1] ?? "").split(",").map((s) => s.trim()));
const effectKeys = new Map([...read("effects.yaml").matchAll(/^- id: (\S+)\n\s+display_name_key: (\S+)/gmu)].map((m) => [m[1] as string, m[2] as string]));

describe("功法被动效果名", () => {
  it("8 条功法、每条 5 个境界节点", () => {
    expect(passiveIds).toHaveLength(40);
  });

  it("键照 effects.yaml 的 display_name_key（loc.effect.<id>.name）", () => {
    expect(passiveIds.filter((id) => effectKeys.get(id) !== `loc.effect.${id}.name`)).toEqual([]);
  });

  it("每个被动都有文案，且不含数字（数值不写进文案）", () => {
    const keys = passiveIds.map((id) => `loc.effect.${id}.name`);
    expect(keys.filter((k) => !hasCopy(k))).toEqual([]);
    expect(keys.filter((k) => /[0-9０-９%％]/u.test(lookupCopy(k)))).toEqual([]);
  });
});
