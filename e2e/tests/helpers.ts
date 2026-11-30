// 数值工作台走查的页面操作辅助。期望数字不在这里，都在 expected/workbench.json。
import { expect, type Page } from "@playwright/test";

const SUBMIT = "计算";
export const seenHashes = new Set<string>();

export type Row = Readonly<Record<string, string>>;

export function field(page: Page, path: string) {
  return page.locator(`[id="f-${path}"]`);
}

export async function open(page: Page, pageId: string): Promise<void> {
  await page.goto(`/#/${pageId}`);
  await expect(page.locator(`article[data-page="${pageId}"]`)).toBeVisible();
}

/**
 * 下拉控件在目录（catalog）加载完成前是文本框，加载完才换成 select。
 * 先等 select 出现再选，不用固定等待（部署后首次运行目录请求较慢）。
 */
export async function choose(page: Page, path: string, value: string): Promise<void> {
  const select = page.locator(`select[id="f-${path}"]`);
  await expect(select).toBeVisible();
  await select.selectOption(value);
}

/** 掉落页等的目录字段：目录加载后是下拉（ops/src/app/pages.ts 的 catalog），用 choose 选，不能 fill。 */
const CATALOG_FIELDS: ReadonlySet<string> = new Set(["monsterRank"]);

export async function fill(page: Page, inputs: Record<string, string>): Promise<void> {
  for (const [path, value] of Object.entries(inputs)) {
    if (CATALOG_FIELDS.has(path)) await choose(page, path, value);
    else await field(page, path).fill(value);
  }
}

export async function tick(page: Page, path: string, on = true): Promise<void> {
  await field(page, path).setChecked(on);
}

export async function setSeed(page: Page, seed: string): Promise<void> {
  await page.locator(".toolbar .field-inline input").fill(seed);
}

/** 点“计算”，等结果区进入“正常”；长任务（仿真、矩阵）按任务轮询，给更长的等待。 */
export async function submit(page: Page, timeoutMs = 10_000): Promise<void> {
  await page.getByRole("button", { name: SUBMIT, exact: true }).click();
  await expect(page.locator('.page-result [data-state="ok"]')).toBeVisible({ timeout: timeoutMs });
}

/** 点“计算”，等结果区进入“该页依赖的任务尚未完成”或“错误”。 */
export async function submitExpectingNotOk(page: Page, state: "disabled" | "error"): Promise<string> {
  await page.getByRole("button", { name: SUBMIT, exact: true }).click();
  const box = page.locator(`.page-result [data-state="${state}"]`);
  await expect(box).toBeVisible();
  return (await box.textContent()) ?? "";
}

/** 结果区里按字段名取一行的值。 */
export function valueOf(page: Page, key: string) {
  return page.locator(`.page-result .tree-row:has(> .tree-key:text-is("${key}")) > .tree-value`).first();
}

/** 结果区里一个对象数组字段对应的表（字段名为 key）。 */
function groupTable(page: Page, key: string) {
  return page.locator(`.page-result .tree-group:has(> .tree-key:text-is("${key}")) table`).first();
}

/** 对象数组字段的全部行，每行是“列名 → 单元格文本”。 */
export async function rows(page: Page, key: string): Promise<Row[]> {
  const table = groupTable(page, key);
  await expect(table).toBeVisible();
  const heads = await table.locator("thead th").allTextContents();
  const cells = await table
    .locator("tbody tr")
    .evaluateAll((trs) => trs.map((tr) => Array.from(tr.children).map((td) => td.textContent ?? "")));
  return cells.map((r) => Object.fromEntries(heads.map((h, i) => [h, r[i] ?? ""])));
}

/** 按某一列的值取行；找不到时抛错并列出已有的值，便于看出是数据变了还是脚本错了。 */
export async function rowWhere(page: Page, key: string, column: string, value: string): Promise<Row> {
  const all = await rows(page, key);
  const hit = all.find((r) => r[column] === value);
  if (!hit) throw new Error(`${key} 表里没有 ${column} = ${value} 的行；现有：${all.map((r) => r[column]).join(", ")}`);
  return hit;
}

/** 结果表某一列的全部单元格文本（页面上第一张含该列的表）。 */
export async function column(page: Page, header: string): Promise<string[]> {
  const table = page.locator(`.page-result table:has(th:text-is("${header}"))`).first();
  const heads = await table.locator("thead th").allTextContents();
  const index = heads.indexOf(header);
  return table.locator("tbody tr").evaluateAll((trs, i) => trs.map((r) => r.children[i]?.textContent ?? ""), index);
}

/** 记下本页配置哈希；所有页的哈希必须一致。 */
export async function recordHash(page: Page): Promise<void> {
  const el = page.getByTestId("config-hash");
  await expect(el).not.toHaveText("—");
  seenHashes.add((await el.textContent()) ?? "");
}
