import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { RECONNECT_POLICY } from "./browser";
import policy from "./reconnect-policy.json";

const BPS_SCALE = 10000;

describe("重连与网络层边界", () => {
  it("重连节奏取自 reconnect-policy.json（net.reconnect_*），抖动由万分比换算", () => {
    expect(RECONNECT_POLICY).toEqual({
      baseDelayMs: policy.baseDelayMs,
      maxDelayMs: policy.maxDelayMs,
      maxAttempts: policy.maxAttempts,
      jitterRatio: policy.jitterBps / BPS_SCALE,
      handshakeTimeoutMs: policy.handshakeTimeoutMs,
    });
  });

  it("网络层不引用界面、状态层与世界模块", () => {
    const dir = __dirname;
    const files = readdirSync(dir).filter((f) => f.endsWith(".ts") && !f.endsWith(".test.ts"));
    for (const f of files) {
      const imports = [...readFileSync(join(dir, f), "utf8").matchAll(/from "(\.\.\/[^"]+)"/gu)].map((m) => m[1] ?? "");
      for (const spec of imports) expect(spec, f).toMatch(/^\.\.\/(gen|i18n)(\/|$)/u);
    }
  });
});
