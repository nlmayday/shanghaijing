import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { LOGIN_LOGO_ID } from "./AccountBrand";

const budget = JSON.parse(readFileSync(fileURLToPath(new URL("../../../budget.config.json", import.meta.url)), "utf8")) as {
  firstScreenImages: { ids: string[]; limitBytes: number };
};

describe("首屏图片名单", () => {
  it("含登录标志 V002，总量上限仍为 400 KB", () => {
    expect(budget.firstScreenImages.ids).toContain(LOGIN_LOGO_ID);
    expect(budget.firstScreenImages.limitBytes).toBe(409600);
  });
});
