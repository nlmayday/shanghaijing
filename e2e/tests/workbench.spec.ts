// 数值工作台走查（试玩清单，docs/tasks/P0/README.md）共 20 步。期望数字都在 expected/workbench.json。
// 与清单不一致或接口未实现的步骤标 test.fixme，原因与实测值见 docs/tasks/P0/C.md 的 C12 进度说明。
import { readFile } from "node:fs/promises";
import { expect, test } from "@playwright/test";
import expected from "../expected/workbench.json" with { type: "json" };
import { choose, column, field, fill, open, recordHash, rowWhere, rows, seenHashes, setSeed, submit, tick, valueOf } from "./helpers";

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


const LONG_MS = 120_000;

/** 页面上的百分比文本（如 76.89%）换成万分比。 */
function bpsOf(text: string | undefined): number {
  return Math.round(Number((text ?? "").replace("%", "")) * 100);
}

test("第 4 步：属性上限截断与溢出行", async ({ page }) => {
  const e = expected.step4;
  await open(page, "caps");
  await choose(page, "classId", e.classId);
  await fill(page, e.inputs);
  await submit(page);
  const row = await rowWhere(page, "stats", "statId", e.stat);
  expect(row["permanentValue"]).toBe(e.permanentValue);
  expect(row["combatValue"]).toBe(e.combatValue);
  expect(row["overflow"]).toBe(e.overflow);
  expect(row["sources"]).toContain(e.overflowMarker);
  await recordHash(page);
});

test("第 4 步（有效暴击）：扣抗暴后有效暴击 55%", async ({ page }) => {
  const e = expected.step4;
  await open(page, "caps");
  await choose(page, "classId", e.classId);
  await fill(page, e.inputs);
  await submit(page);
  const row = await rowWhere(page, "stats", "statId", e.stat);
  expect(row["versusTargetValue"]).toBe(e.versusTargetValue);
});

test("第 7 步：境界与面板，裸装与标准装备", async ({ page }) => {
  const e = expected.step7;
  await open(page, "realm");
  await choose(page, "classId", e.classId);
  await fill(page, e.inputs);
  await submit(page);
  for (const [stat, value] of Object.entries(e.bare)) {
    expect((await rowWhere(page, "bareStats", "statId", stat))["value"]).toBe(value);
  }
  await recordHash(page);

  await tick(page, "includeStandardEquipment");
  await submit(page);
  const w = e.withStandardEquipment;
  const min = (await rowWhere(page, "stats", "statId", "ATK_MIN"))["permanentValue"];
  const max = (await rowWhere(page, "stats", "statId", "ATK_MAX"))["permanentValue"];
  expect([min, max]).toEqual([w.ATK_MIN, w.ATK_MAX]);
  expect((Number(min) + Number(max)) / 2).toBe(w.atkAvg);
  expect((await rowWhere(page, "stats", "statId", "HP_MAX"))["permanentValue"]).toBe(w.HP_MAX);
  expect((await rowWhere(page, "stats", "statId", "DEF"))["permanentValue"]).toBe(w.DEF);
  await recordHash(page);
});

test("第 8 步：技能灵力消耗与算式，八功法在目标区间内", async ({ page }) => {
  const e = expected.step8;
  await open(page, "skill");
  await fill(page, e.inputs);
  await tick(page, "includeManualOutput");
  await choose(page, "referenceManualId", e.reference);
  await submit(page);
  const skill = await rowWhere(page, "skills", "skillId", e.inputs.skillIds);
  expect(skill["mpCost"]).toBe(e.mpCost);
  expect(skill["formulaText"]).toBe(e.formulaText);
  expect((await rowWhere(page, "manualOutputs", "manualId", e.manual))["withinTarget"]).toBe(e.withinTarget);
  await recordHash(page);
});

test("第 8 步（比值）：万灵契兽相对青冥杀伐在 72%–80% 目标区间内", async ({ page }) => {
  const e = expected.step8;
  await open(page, "skill");
  await fill(page, e.inputs);
  await tick(page, "includeManualOutput");
  await choose(page, "referenceManualId", e.reference);
  await submit(page);
  const ratio = bpsOf((await rowWhere(page, "manualOutputs", "manualId", e.manual))["ratioVsReferenceBps"]);
  expect(ratio).toBeGreaterThanOrEqual(e.ratioMinBps);
  expect(ratio).toBeLessThanOrEqual(e.ratioMaxBps);
});

test("第 9 步：装备生成（灵品武器基础攻击；神品戒指超预算处理）", async ({ page }) => {
  const e = expected.step9;
  await open(page, "equipment");
  await choose(page, "slotId", e.weapon.slotId);
  await choose(page, "qualityId", e.weapon.qualityId);
  await fill(page, e.weapon.inputs);
  await submit(page);
  expect((await rowWhere(page, "baseStats", "statId", "ATK_AVG"))["value"]).toBe(e.weapon.baseAttack);
  await recordHash(page);

  await choose(page, "slotId", e.ring.slotId);
  await choose(page, "qualityId", e.ring.qualityId);
  await fill(page, e.ring.inputs);
  await submit(page);
  await expect(valueOf(page, "overBudgetHandled")).toHaveText(e.ring.overBudgetHandled);
  expect((await rows(page, "adjustments"))[0]?.["action"]).toBe(e.ring.firstAdjustment);
  await recordHash(page);
});

test("第 10 步：整套强化 +0 到 +12 的材料与灵石", async ({ page }) => {
  const e = expected.step10.enhance;
  await open(page, "production");
  await choose(page, "op", e.op);
  await fill(page, e.inputs);
  await submit(page);
  await expect(valueOf(page, "materialAmount")).toHaveText(e.materialAmount);
  await expect(valueOf(page, "spiritStoneBaseAmount")).toHaveText(e.spiritStoneBaseAmount);
  await expect(valueOf(page, "spiritStoneAmount")).toHaveText(e.spiritStoneAmount);
  await recordHash(page);
});

test("第 10 步（继承）：化神强化继承给元婴装备被拒绝并给出原因", async ({ page }) => {
  const e = expected.step10.inherit;
  await open(page, "production");
  await choose(page, "op", e.op);
  await choose(page, "inherit.sourceSlotId", e.slot);
  await choose(page, "inherit.targetSlotId", e.slot);
  await fill(page, e.inputs);
  await submit(page);
  await expect(valueOf(page, "rejectReason")).toHaveText(e.rejectReason);
  await expect(valueOf(page, "allowed")).toHaveCount(0);
  await recordHash(page);
});

test("第 11 步：兽魂被动数值与合成灵石费", async ({ page }) => {
  const e = expected.step11;
  await open(page, "soul");
  await choose(page, "speciesId", e.soul.speciesId);
  await choose(page, "qualityId", e.soul.qualityId);
  await fill(page, e.soul.inputs);
  await submit(page);
  await expect(valueOf(page, "statId")).toHaveText(e.soul.statId);
  await expect(valueOf(page, "resolvedValue")).toHaveText(e.soul.resolvedValue);
  await recordHash(page);

  await choose(page, "speciesId", e.synthesis.speciesId);
  await choose(page, "qualityId", e.synthesis.qualityId);
  await fill(page, e.synthesis.inputs);
  await submit(page);
  await expect(valueOf(page, "outputQualityId")).toHaveText(e.synthesis.outputQualityId);
  await expect(valueOf(page, "spiritStoneAmount")).toHaveText(e.synthesis.spiritStoneAmount);
  await recordHash(page);
});

test("第 12 步：掉落模拟的实测值落在置信区间内，门派武器每小时期望", async ({ page }) => {
  test.setTimeout(LONG_MS);
  const e = expected.step12;
  await open(page, "loot");
  await setSeed(page, e.seed);
  await choose(page, "qualityPoolId", e.qualityPoolId);
  await fill(page, e.inputs);
  await submit(page, LONG_MS);
  const estimates = await rows(page, "estimates");
  expect(estimates.length).toBeGreaterThan(0);
  for (const r of estimates) expect(r["withinCi"], `${r["metricId"]} 应落在置信区间内`).toBe("✓");
  expect((await rowWhere(page, "estimates", "metricId", "equip.success"))["theoreticalMicro"]).toBe(e.equipSuccessTheory);
  expect((await rowWhere(page, "hourly", "metricId", "equip.class_weapon"))["perHourMicro"]).toBe(e.classWeaponPerHour);
  await recordHash(page);
});

test("第 12 步（抽样量）：一百万次抽样走异步任务，实测值落在置信区间内", async ({ page }) => {
  test.setTimeout(LONG_MS * 3);
  const e = expected.step12;
  await open(page, "loot");
  await setSeed(page, e.seed);
  await choose(page, "qualityPoolId", e.qualityPoolId);
  await fill(page, { ...e.inputs, samples: e.samplesListed });
  await submit(page, LONG_MS * 3);
  await expect(valueOf(page, "samples")).toHaveText(e.samplesListed);
  for (const r of await rows(page, "estimates")) expect(r["withinCi"], `${r["metricId"]} 应落在置信区间内`).toBe("✓");
  expect((await rowWhere(page, "hourly", "metricId", "equip.class_weapon"))["perHourMicro"]).toBe(e.classWeaponPerHour);
  await recordHash(page);
});

test("第 13 步：寻宝幸运 40 的最终概率与无幸运概率并列", async ({ page }) => {
  test.setTimeout(LONG_MS);
  const e = expected.step13;
  await open(page, "loot");
  await setSeed(page, expected.step12.seed);
  await choose(page, "qualityPoolId", e.qualityPoolId);
  await fill(page, { ...e.inputs, luck: e.luck });
  await submit(page, LONG_MS);
  for (const q of ["fan", "ling", "bao"] as const) {
    const r = await rowWhere(page, "luck", "qualityId", q);
    expect(r["withLuckMicro"]).toBe(e.withLuck[q]);
    expect(r["withoutLuckMicro"]).toBe(e.withoutLuck[q]);
  }
  await recordHash(page);
});

test("第 14 步：罪恶值 850 为重度红名，给出罚没比例与上限", async ({ page }) => {
  const e = expected.step14;
  await open(page, "risk");
  await fill(page, e.sin);
  await submit(page);
  await expect(valueOf(page, "redNameTierId")).toHaveText(e.redNameTierId);
  await expect(valueOf(page, "confiscationBps")).toHaveText(e.confiscationBps);
  await expect(valueOf(page, "confiscationCapAmount")).toHaveText(e.confiscationCapAmount);
  await recordHash(page);
});

test("第 14 步（洞天抵押）：八座洞天的抵押额列表", async ({ page }) => {
  const e = expected.step14;
  await open(page, "risk");
  await fill(page, e.sin);
  await submit(page);
  const grottos = await rows(page, "grottos");
  expect(grottos).toHaveLength(e.grottoCount);
  expect(grottos[0]?.["collateralAmount"]).toBe(e.firstCollateral);
  for (const g of grottos.slice(-2)) expect(g["collateralAmount"]).toBe(e.lastTwoCollateral);
});

test("第 15 步：对局时长的仿真分位、长区间与观察线、阻塞线", async ({ page }) => {
  test.setTimeout(LONG_MS);
  const e = expected.step15;
  await open(page, "match");
  await setSeed(page, e.seed);
  await choose(page, "band", e.band);
  await choose(page, "bandEnd", e.bandEnd);
  await choose(page, "attackerManualId", e.manual);
  await choose(page, "defenderManualId", e.manual);
  await fill(page, { simulations: e.simulations });
  await submit(page, LONG_MS);
  const p50 = Number(await valueOf(page, "p50").textContent());
  const p90 = Number(await valueOf(page, "p90").textContent());
  expect(p50).toBeGreaterThanOrEqual(e.simMinMs);
  expect(p50).toBeLessThanOrEqual(p90);
  expect(p90).toBeLessThanOrEqual(e.simMaxMs);
  await expect(valueOf(page, "bracket")).toHaveText(e.bracket);
  for (const [k, v] of Object.entries(e.thresholds)) await expect(valueOf(page, k)).toHaveText(v);
  await recordHash(page);
});

test("第 15 步（静态估算标记）：缺估算输入的格明确标“无静态估算”", async ({ page }) => {
  test.setTimeout(LONG_MS);
  const e = expected.step15;
  await open(page, "match");
  await setSeed(page, e.seed);
  await choose(page, "band", e.band);
  await choose(page, "bandEnd", e.noEstimateBandEnd);
  await choose(page, "attackerManualId", e.manual);
  await choose(page, "defenderManualId", e.manual);
  await fill(page, { simulations: e.simulations });
  await submit(page, LONG_MS);
  await expect(valueOf(page, "staticEstimateUnavailable")).toHaveText(e.noStaticEstimate);
  await recordHash(page);
});

test("第 15 步（静态估算）：静态估算约 50.2 秒", async ({ page }) => {
  const e = expected.step15;
  await open(page, "match");
  await choose(page, "band", e.band);
  await choose(page, "bandEnd", e.bandEnd);
  await choose(page, "attackerManualId", e.manual);
  await choose(page, "defenderManualId", e.manual);
  await fill(page, { simulations: e.simulations });
  await submit(page, LONG_MS);
  // 页面显示三位小数（实算 50.158 s），清单与 04§3.1 表按一位小数写 50.2：四舍五入到一位后相等。
  await expect(valueOf(page, "staticEstimateMs")).toHaveText(/^\d+\.\d+ s$/);
  const seconds = Number.parseFloat((await valueOf(page, "staticEstimateMs").textContent()) ?? "");
  expect(seconds.toFixed(1)).toBe(e.staticEstimate);
});

test("第 16 步：战斗矩阵 128 格总览", async ({ page }) => {
  test.setTimeout(LONG_MS);
  const e = expected.step16;
  await open(page, "matrix");
  await setSeed(page, e.seed);
  await submit(page, LONG_MS);
  await expect(valueOf(page, "totalCells")).toHaveText(e.totalCells);
  const cells = await rows(page, "cells");
  expect(cells).toHaveLength(Number(e.totalCells));
  for (const c of cells) expect(c["verdict"]).toMatch(/^VERDICT_/);
  await recordHash(page);
});

// 同种子再提交一次命中已完成的任务：首个响应就带结果（C.md C12 进度说明 #9）。
test("第 16 步（格子详情、越线标记、下载）", async ({ page }) => {
  test.setTimeout(LONG_MS);
  const e = expected.step16;
  await open(page, "matrix");
  await setSeed(page, e.seed);
  await submit(page, LONG_MS);
  const cells = page.locator(".page-result [data-cell-id]");
  await expect(cells).toHaveCount(Number(e.totalCells));
  const verdicts = await cells.evaluateAll((els) => els.map((el) => el.getAttribute("data-verdict") ?? ""));
  for (const v of verdicts) expect(v).toMatch(/^VERDICT_/);
  // 不同判定的标记文字互不相同（通过、越观察线、触及阻塞线）。
  const marks = new Map<string, string>();
  for (const el of await cells.all()) {
    marks.set((await el.getAttribute("data-verdict")) ?? "", (await el.locator(".verdict-mark").textContent()) ?? "");
  }
  expect(new Set(marks.values()).size).toBe(marks.size);
  await cells.first().click();
  await expect(page.getByTestId("cell-detail")).toContainText("ehp");
  const link = page.locator('.page-result a.report-link[href*="report"]');
  await expect(link).toHaveAttribute("download", "");
  const download = page.waitForEvent("download");
  await link.click();
  const report = JSON.parse(await readFile(await (await download).path(), "utf8")) as { cells?: unknown[] };
  expect(report.cells).toHaveLength(Number(e.totalCells));
  await recordHash(page);
});

test("第 17 步：毕业周期 G1、G2、G3 的有效小时、目标值与强化占比", async ({ page }) => {
  test.setTimeout(LONG_MS);
  const e = expected.step17;
  await open(page, "graduation");
  await setSeed(page, e.seed);
  await fill(page, { bands: e.bands });
  await submit(page, LONG_MS);
  const bands = await rows(page, "bands");
  for (const [band, count] of Object.entries(e.rowsPerBand)) {
    expect(bands.filter((r) => r["band"] === band)).toHaveLength(count);
  }
  for (const r of bands) {
    const eff = JSON.parse(r["effectiveMs"] ?? "{}") as Record<string, string>;
    const [p10, p50, p90] = [eff["p10"], eff["p50"], eff["p90"]].map(Number) as [number, number, number];
    expect(p10).toBeGreaterThan(0);
    expect(p10).toBeLessThanOrEqual(p50);
    expect(p50).toBeLessThanOrEqual(p90);
    expect(r["targetP50Ms"]).toMatch(/\d/);
    expect(r["targetP90Ms"]).toMatch(/\d/);
    expect(r["enhancementShareBps"]).toMatch(/^\d+(\.\d+)?%$/);
  }
  await recordHash(page);
});

test("第 18 步：奖励总账各来源账户与合计", async ({ page }) => {
  const e = expected.step18;
  await open(page, "ledger");
  await choose(page, "realmId", e.realmId);
  await submit(page);
  const lines = await rows(page, "lines");
  expect(lines.find((l) => l["accountId"] === e.stoneSourcesAccount), "有灵石来源合计行").toBeDefined();
  expect(lines.filter((l) => l["parentAccountId"] === e.stoneSourcesAccount).length).toBeGreaterThan(0);
  for (const l of lines) expect(l["withinCap"], `${l["accountId"]} 不超过上限`).toBe("✓");
  await recordHash(page);
});

test("第 18 步（任务子账）：任务子账实际占用 42.75r", async ({ page }) => {
  const e = expected.step18;
  await open(page, "ledger");
  await choose(page, "realmId", e.realmId);
  await submit(page);
  const sub = (await rows(page, "lines")).filter((l) => l["parentAccountId"]?.startsWith("BUD-QUEST") && l["resource"] === "LEDGER_RESOURCE_SPIRIT_STONE");
  for (const l of sub) expect(l["withinCap"], `${l["accountId"]} 不超过上限`).toBe("✓");
  const usedMicro = sub.reduce((n, l) => n + Math.round(Number(l["usedMicro"] || 0) * 1e6), 0);
  expect((usedMicro / 1e6).toString()).toBe(e.questUsedR);
  await recordHash(page);
});

test("第 19 步：待核项四条各有口径、结论与建议", async ({ page }) => {
  test.setTimeout(LONG_MS);
  const e = expected.step19;
  await open(page, "review");
  await expect(page.locator('.page-result [data-state="ok"]')).toBeVisible({ timeout: LONG_MS });
  const items = await rows(page, "items");
  expect(items.map((r) => r["itemId"])).toEqual(e.itemIds);
  for (const r of items) {
    expect(r["scope"], `${r["itemId"]} 口径`).not.toBe("");
    expect(r["recommendation"], `${r["itemId"]} 建议`).not.toBe("");
    expect(r["meetsTarget"], `${r["itemId"]} 结论`).toMatch(/^[✓✗]$/);
    expect(r["inputs"], `${r["itemId"]} 输入口径`).not.toBe("");
  }
  // P1-D20（DEC-2026-112）调整品阶权重后，G2 四件套基准格满足目标（P50 21.01 / P90 41.28 对 30 / 60）。
  for (const [id, want] of Object.entries(e.meets)) {
    expect((await rowWhere(page, "items", "itemId", id))["meetsTarget"], `${id} 当前结论`).toBe(want);
  }
  await recordHash(page);
});

test("第 20 步：参数覆盖重算，关闭后恢复，配置不变", async ({ page }) => {
  test.setTimeout(LONG_MS * 2);
  const e = expected.step20;
  const loot = e.loot;
  const runLoot = async (): Promise<void> => {
    await open(page, "loot");
    await setSeed(page, loot.seed);
    await choose(page, "qualityPoolId", loot.qualityPoolId);
    await fill(page, loot.inputs);
    await submit(page, LONG_MS);
  };
  const equipTheory = async (): Promise<string | undefined> => (await rowWhere(page, "estimates", "metricId", "equip.success"))["theoreticalMicro"];

  await open(page, "home");
  await recordHash(page);
  const baseHash = [...seenHashes][0];

  // 基线：普通怪装备成功率理论值 2%。
  await runLoot();
  expect(await equipTheory()).toBe(e.equipSuccessTheoryBase);

  // 打开参数覆盖，把装备抽取率改为 3%，重算。
  await page.getByRole("button", { name: "打开参数覆盖", exact: true }).click();
  await page.getByRole("button", { name: "添加一项", exact: true }).click();
  await page.getByLabel("参数引用串或行字段定位").fill(e.key);
  await page.getByLabel("新值（JSON 字面量）").fill(e.value);
  await expect(page.getByTestId("override-banner")).toBeVisible();
  await submit(page, LONG_MS);
  expect(await equipTheory()).toBe(e.equipSuccessTheoryOverride);
  await recordHash(page);

  // 覆盖差异页：档位周期与经济差异报告。
  await page.getByRole("link", { name: "覆盖差异", exact: true }).click();
  await expect(page.locator('article[data-page="impact"]')).toBeVisible();
  await setSeed(page, e.impactSeed);
  await submit(page, LONG_MS);
  const diffs = await rows(page, "diffs");
  expect(diffs.length).toBeGreaterThan(0);
  expect(new Set(diffs.map((d) => d["report"])).size).toBeGreaterThanOrEqual(2);
  await recordHash(page);

  // 关闭覆盖：数字恢复，配置哈希不变。
  await page.getByRole("button", { name: "关闭参数覆盖", exact: true }).click();
  await expect(page.getByTestId("override-banner")).toHaveCount(0);
  await runLoot();
  expect(await equipTheory()).toBe(e.equipSuccessTheoryBase);
  await recordHash(page);
  expect([...seenHashes][0]).toBe(baseHash);
});

test("各页配置哈希一致", () => {
  expect([...seenHashes]).toHaveLength(1);
});
