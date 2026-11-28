// 数值工作台走查（试玩清单，docs/tasks/P0/README.md）。已覆盖第 1、2、3、5、6 步；
// 其余步骤等 P0-D16 完成后补。期望数字都在 expected/workbench.json。
import { expect, test, type Page } from "@playwright/test";
import expected from "../expected/workbench.json" with { type: "json" };

const SUBMIT = "计算";
const seenHashes = new Set<string>();

function field(page: Page, path: string) {
  return page.locator(`[id="f-${path}"]`);
}

async function open(page: Page, pageId: string): Promise<void> {
  await page.goto(`/#/${pageId}`);
  await expect(page.locator(`article[data-page="${pageId}"]`)).toBeVisible();
}

/**
 * 下拉控件在目录（catalog）加载完成前是文本框，加载完才换成 select。
 * 先等 select 出现再选，不用固定等待（部署后首次运行目录请求较慢）。
 */
async function choose(page: Page, path: string, value: string): Promise<void> {
  const select = page.locator(`select[id="f-${path}"]`);
  await expect(select).toBeVisible();
  await select.selectOption(value);
}

async function fill(page: Page, inputs: Record<string, string>): Promise<void> {
  for (const [path, value] of Object.entries(inputs)) {
    await field(page, path).fill(value);
  }
}

async function submit(page: Page): Promise<void> {
  await page.getByRole("button", { name: SUBMIT, exact: true }).click();
  await expect(page.locator('.page-result [data-state="ok"]')).toBeVisible();
}

/** 结果区里按字段名取一行的值。 */
function valueOf(page: Page, key: string) {
  return page.locator(`.page-result .tree-row:has(> .tree-key:text-is("${key}")) > .tree-value`).first();
}

/** 结果表某一列的全部单元格文本。 */
async function column(page: Page, header: string): Promise<string[]> {
  const table = page.locator(`.page-result table:has(th:text-is("${header}"))`).first();
  const heads = await table.locator("thead th").allTextContents();
  const index = heads.indexOf(header);
  return table.locator("tbody tr").evaluateAll((rows, i) => rows.map((r) => r.children[i]?.textContent ?? ""), index);
}

/** 记下本页配置哈希；所有页的哈希必须一致。 */
async function recordHash(page: Page): Promise<void> {
  const el = page.getByTestId("config-hash");
  await expect(el).not.toHaveText("—");
  seenHashes.add((await el.textContent()) ?? "");
}

test.describe.configure({ mode: "serial" });

test("第 1 步：首页显示配置版本、哈希与校验状态", async ({ page }) => {
  const e = expected.step1;
  await open(page, "home");
  await expect(page.locator(".status-view")).toBeVisible();
  await recordHash(page);
  await expect(page.locator(".meta-bar")).toContainText("dev-");
  const rows = page.locator(".status-view tr[data-check-state]");
  expect(await rows.count()).toBeGreaterThanOrEqual(e.minChecks);
  await expect(page.locator(`tr[data-check-state="CHECK_STATE_PASS"]`).first()).toContainText(e.passText);
  await expect(page.locator(`tr[data-check-state="CHECK_STATE_FAIL"]`)).toHaveCount(0);
  await expect(page.locator(".status-view").getByText(e.noDataText).first()).toBeVisible();
});

test("第 2 步：伤害 PVE 与 PVP", async ({ page }) => {
  const e = expected.step2;
  await open(page, "damage");
  await fill(page, e.inputs);
  await choose(page, "sceneType", "PVE");
  await submit(page);
  await expect(valueOf(page, "normalDamage")).toHaveText(e.pve.normalDamage);
  await expect(valueOf(page, "critDamage")).toHaveText(e.pve.critDamage);
  expect(await column(page, "stage")).toHaveLength(e.stepCount);
  await recordHash(page);

  await choose(page, "sceneType", "PVP");
  await submit(page);
  await expect(valueOf(page, "normalDamage")).toHaveText(e.pvp.normalDamage);
  await expect(valueOf(page, "critDamage")).toHaveText(e.pvp.critDamage);
  await recordHash(page);
});

test("第 3 步：防御处理得到有效防御", async ({ page }) => {
  const e = expected.step3;
  await open(page, "damage");
  await fill(page, e.inputs);
  await choose(page, "sceneType", "PVE");
  await submit(page);
  await expect(valueOf(page, "effectiveDefense")).toHaveText(e.effectiveDefense);
  await recordHash(page);
});

test("第 5 步：治疗样例与五秒恢复预算", async ({ page }) => {
  const e = expected.step5;
  await open(page, "heal");
  await choose(page, "sceneType", "PVP");
  await fill(page, e.heal);
  await submit(page);
  await expect(valueOf(page, "theoretical")).toHaveText(e.theoretical);
  await recordHash(page);

  await field(page, "heal.targetMissingHp").fill(e.missingHp);
  await submit(page);
  await expect(valueOf(page, "actual")).toHaveText(e.actualWhenMissing);

  await open(page, "heal");
  await choose(page, "sceneType", "PVP");
  await fill(page, { avgAttack: e.heal.avgAttack, targetMaxHp: e.heal.targetMaxHp, recoveryEvents: e.recovery.events });
  await submit(page);
  expect(await column(page, "applied")).toEqual(e.recovery.applied);
  await recordHash(page);
});

test("第 6 步：控制递减", async ({ page }) => {
  const e = expected.step6;
  await open(page, "control");
  await choose(page, "drGroup", "HARD");
  await fill(page, e.inputs);
  await submit(page);
  const durations = await column(page, "durationMs");
  expect(durations.slice(0, e.durations.length)).toEqual(e.durations);
  if (e.lastImmune) {
    const immune = await column(page, "immune");
    expect(immune[immune.length - 1]).toBe("✓");
  }
  await recordHash(page);
});

test("各页配置哈希一致", () => {
  expect([...seenHashes]).toHaveLength(1);
});
