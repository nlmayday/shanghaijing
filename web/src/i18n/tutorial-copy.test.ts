// 教学文案（P2-B15）：tutorial_flows.yaml、tutorial_steps.yaml 里的 display_name_key、title_key、hint_key 经 TutorialStep 与帮助列表下发，
// 客户端在新手引导文案表里查；每个键都要有文案，否则提示条显示的是键名。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { zhCNTutorial } from "./locales/zh-CN-tutorial";

const read = (file: string): string => readFileSync(fileURLToPath(new URL(`../../../data/config/quest/${file}`, import.meta.url)), "utf8");
const keysOf = (text: string): string[] => [...text.matchAll(/(?:display_name_key|title_key|hint_key):\s*(loc\.[a-z0-9_.]+)/gu)].map((m) => m[1] as string);
const configKeys = [...keysOf(read("tutorial_flows.yaml")), ...keysOf(read("tutorial_steps.yaml"))];

describe("教学文案覆盖", () => {
  it("配置里读到了教学键（防正则失配）", () => {
    expect(configKeys.length).toBeGreaterThan(10);
  });

  it("配置里每个教学名、标题、提示键都有文案", () => {
    expect(configKeys.filter((k) => !(k in zhCNTutorial))).toEqual([]);
  });
});
