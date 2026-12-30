// GM 测试号（验收甲 c15-jia、验收乙 c15-yi，testAccount=true）登录进世界。只用账号文件里已有的号，
// 不让 accounts.ts 顺手注册新号（新号不是测试号）；不点确认顶号。
import { existsSync, readFileSync } from "node:fs";
import { expect, type Page } from "@playwright/test";
import { ensureAlive } from "../tests/world-entry";

const ROSTER = '[data-screen="UI-ROLE-001"]';

export interface Tester {
  /** 账号文件里的键（c15-jia、c15-yi）。 */
  readonly role: string;
  /** 角色名（选角卡上按它挑）。 */
  readonly name: string;
}

export const JIA: Tester = { role: "c15-jia", name: "验收甲" };
export const YI: Tester = { role: "c15-yi", name: "验收乙" };

function knownCredentials(role: string): { accountName: string; password: string } | null {
  const file = process.env["SHJ_E2E_ACCOUNTS"] ?? "";
  if (file === "" || !existsSync(file)) return null;
  const entry = (JSON.parse(readFileSync(file, "utf8")) as Record<string, { accountName?: string; password?: string }>)[role];
  return entry?.accountName && entry.password ? { accountName: entry.accountName, password: entry.password } : null;
}

export async function enterAsTester(p: Page, t: Tester): Promise<void> {
  const c = knownCredentials(t.role);
  if (c === null) throw new Error(`账号文件里没有 ${t.role}（设 SHJ_E2E_ACCOUNTS）`);
  await p.goto("/");
  await p.getByLabel("账号名").fill(c.accountName);
  await p.getByLabel("密码", { exact: true }).fill(c.password);
  await p.getByRole("button", { name: "进入游戏" }).click();
  const takeover = p.getByRole("button", { name: "确认顶号" });
  await expect(takeover.or(p.locator(ROSTER))).toBeVisible({ timeout: 20_000 });
  if (await takeover.isVisible()) throw new Error(`${t.role} 正在线上，不顶号`);
  await p.locator("[data-testid^='role-card-']", { hasText: t.name }).first().click();
  await p.getByRole("button", { name: "进入游戏" }).first().click();
  await expect(p.getByTestId("hud-self")).toBeVisible({ timeout: 30_000 });
  await ensureAlive(p);
}
