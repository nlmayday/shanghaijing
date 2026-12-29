// 状态、功法与功法被动的说明（P2-F01，后端 f/P2-F01-loc 给 status、manuals、effects 三张表加 desc_key，2026-12-29）：
// 这三张表里每个 desc_key 在客户端文案表里都有一句说明。技能表（skills.yaml）的怪物技能与兽魂神通说明另做，不在这里查。
// 说明不写数字：时长、层数、次数都在配置里，改配置时文案不会跟着错（同 passive-names.test）。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { hasCopy, lookupCopy } from "./index";

const read = (path: string): string => readFileSync(fileURLToPath(new URL(`../../../data/config/skill/${path}`, import.meta.url)), "utf8");
const descKeys = (path: string): readonly string[] => [...read(path).matchAll(/^\s+desc_key: (loc\.\S+)/gmu)].map((m) => m[1] as string);

describe("状态、功法与被动的说明文案", () => {
  const status = descKeys("status.yaml");
  const manuals = descKeys("manuals.yaml");
  const effects = descKeys("effects.yaml");

  it("三张表都带说明键：状态 25、功法 8、炼气与筑基节点被动 16", () => {
    expect([status.length, manuals.length, effects.length]).toEqual([25, 8, 16]);
  });

  it("每个说明键都有文案", () => {
    expect([...status, ...manuals, ...effects].filter((k) => !hasCopy(k))).toEqual([]);
  });

  it("状态、功法与被动的说明不含数字", () => {
    expect([...status, ...manuals, ...effects].filter((k) => /[0-9０-９%％]/u.test(lookupCopy(k)))).toEqual([]);
  });
});
