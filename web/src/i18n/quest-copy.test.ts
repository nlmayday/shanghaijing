// 主线与对白文案（P2-D07）：data/config/quest 下的任务名、目标、奖励包、对白键，以及地标名，经任务追踪、任务日志、NPC 对话下发；
// 客户端在世界文案表里查（进世界前已加载），每个键都要有文案，否则界面显示的是键名。
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { zhCNWorld } from "./locales/zh-CN-world";
import { zhCNWorldLate } from "./locales/zh-CN-world-late";

const dir = (sub: string): string => fileURLToPath(new URL(`../../../data/config/${sub}/`, import.meta.url));
const yamls = (sub: string): string[] => readdirSync(dir(sub)).filter((f) => f.endsWith(".yaml")).map((f) => readFileSync(dir(sub) + f, "utf8"));
const KEY = /loc\.(?:dialogue|quest|world\.landmark)\.[a-z0-9_]+(?:\.[a-z0-9_]+)*/gu;
const allKeys = [...new Set([...yamls("quest"), readFileSync(dir("world") + "landmarks.yaml", "utf8")].flatMap((t) => t.match(KEY) ?? []))];
// 去掉只是别的键前缀的写法（配置注释里的 loc.quest.obj. 这类说明）。
const configKeys = allKeys.filter((k) => !allKeys.some((o) => o !== k && o.startsWith(`${k}.`)));
const table: Readonly<Record<string, string>> = { ...zhCNWorld, ...zhCNWorldLate };

describe("主线、对白与地标文案覆盖", () => {
  it("配置里读到了键（防正则失配）", () => {
    expect(configKeys.length).toBeGreaterThan(40);
  });

  it("配置里每个任务名、目标、奖励包、对白、地标键都有文案", () => {
    expect(configKeys.filter((k) => !(k in table))).toEqual([]);
  });
});
