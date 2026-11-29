import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { create } from "@bufbuild/protobuf";
import { EntityLeftSchema } from "../../gen/shj/v1/world_pb";
import { createWorldStore } from "./store";
import { appearance, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "./testing/fixtures";

const dir = fileURLToPath(new URL(".", import.meta.url));
const sources = readdirSync(dir)
  .filter((f) => f.endsWith(".ts") && !f.endsWith(".test.ts"))
  .map((f) => ({ f, text: readFileSync(`${dir}${f}`, "utf8") }));

describe("可见实体只来自服务端", () => {
  it("实体数量完全由进入与离开消息决定，与任何画面参数无关", () => {
    const store = createWorldStore(TEST_PARAMS);
    const many = Array.from({ length: 300 }, (_, i) => appearance(BigInt(100 + i), i * 10, 0));
    store.applyEnvelope(snapshotEnvelope(1, many), 0);
    expect(store.get().entities.size).toBe(300);
    store.applyEnvelope(updateEnvelope(2, { left: [create(EntityLeftSchema, { entityId: 100n })] }), 50);
    expect(store.get().entities.size).toBe(299);
  });

  it("状态层源码不涉及视口、屏幕、画质，也不引用 PixiJS 或 DOM", () => {
    for (const { f, text } of sources) {
      const code = text.replace(/\/\/.*$/gm, "").replace(/\/\*[\s\S]*?\*\//g, "");
      expect(code, f).not.toMatch(/viewport|innerWidth|innerHeight|screen\b|quality|devicePixelRatio|pixi|document\.|window\./i);
    }
  });

  it("不写死 tick 频率：源码里没有 20 或 50 之类的 tick 间隔字面量", () => {
    for (const { f, text } of sources) {
      const code = text.replace(/\/\/.*$/gm, "").replace(/\/\*[\s\S]*?\*\//g, "");
      expect(code, f).not.toMatch(/\b(?:tickHz|TICK_HZ)\s*=\s*[1-9]\d*/);
    }
  });
});
