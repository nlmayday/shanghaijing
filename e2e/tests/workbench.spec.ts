// 数值工作台走查（试玩清单，docs/tasks/P0/README.md）共 20 步。期望数字都在 expected/workbench.json。
// 与清单不一致或接口未实现的步骤标 test.fixme，原因与实测值见 docs/tasks/P0/C.md 的 C12 进度说明。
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

/**
 * 任务类页面（矩阵、毕业周期、覆盖差异）每次用新种子：同种子同输入命中任务缓存时，
 * 首次响应已是 DONE 但不含结果，页面只显示任务信息（C.md C12 进度说明 #9）。
 * 这几页的断言只看结构，不依赖具体数字。
 */
function freshSeed(): string {
  return String(Date.now());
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
  test.fixme(true, "CalcAttributePanel 不返回 versusTargetValue，服务端未用 targetCritResistBps；清单 55%（5500），实测无此列（C.md C12 进度说明 #1）");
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

test("第 8 步（比值）：万灵契兽相对青冥杀伐 76.1%", async ({ page }) => {
  test.fixme(true, "清单 76.1%，工作台实测 76.89%（ratioVsReferenceBps=7689，区间 72%–80% 内）；P0-A08 的 76.1% 是另一口径（C.md C12 进度说明 #2）");
  const e = expected.step8;
  await open(page, "skill");
  await fill(page, e.inputs);
  await tick(page, "includeManualOutput");
  await choose(page, "referenceManualId", e.reference);
  await submit(page);
  expect((await rowWhere(page, "manualOutputs", "manualId", e.manual))["ratioVsReferenceBps"]).toBe(e.ratioListed);
});

test("第 9 步：装备生成（灵品武器基础攻击；神品戒指超预算处理）", async ({ page }) => {
  test.fixme(true, "GenerateEquipment 对固定资质与强制词条返回“未实现”（页面显示“该页依赖的任务尚未完成”）；不给资质时模板匹配失败（C.md C12 进度说明 #3）");
  const e = expected.step9;
  await open(page, "equipment");
  await choose(page, "slotId", e.weapon.slotId);
  await choose(page, "qualityId", e.weapon.qualityId);
  await fill(page, e.weapon.inputs);
  await submit(page);
  await expect(valueOf(page, "baseAttack")).toHaveText(e.weapon.baseAttack);

  await choose(page, "slotId", e.ring.slotId);
  await choose(page, "qualityId", e.ring.qualityId);
  await fill(page, e.ring.inputs);
  await submit(page);
  await expect(page.locator(".page-result")).toContainText("budget");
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

test("第 12 步（抽样量）：一百万次抽样", async ({ page }) => {
  test.fixme(true, "工作台同步抽样上限 20 万次（SimulateLoot 返回 samples must be 1–200000，P0-D15 已写明）；清单写一百万次（C.md C12 进度说明 #4）");
  const e = expected.step12;
  await open(page, "loot");
  await choose(page, "qualityPoolId", e.qualityPoolId);
  await fill(page, { ...e.inputs, samples: e.samplesListed });
  await submit(page, LONG_MS);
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
  test.fixme(true, "CalcRisk 响应的 grottos 为空（服务端未填 GrottoCollateral），页面没有抵押额列表（C.md C12 进度说明 #5）");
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
  await expect(valueOf(page, "p50")).toHaveText(e.p50);
  await expect(valueOf(page, "p90")).toHaveText(e.p90);
  await expect(valueOf(page, "bracket")).toHaveText(e.bracket);
  for (const [k, v] of Object.entries(e.thresholds)) await expect(valueOf(page, k)).toHaveText(v);
  await recordHash(page);
});

test("第 15 步（静态估算）：静态估算约 50.2 秒", async ({ page }) => {
  test.fixme(true, "CalcMatchDuration 响应没有 staticEstimateMs（静态估算器逐格输入未配置，页面表单字段说明已注明）；清单约 50.2 秒（C.md C12 进度说明 #6）");
  const e = expected.step15;
  await open(page, "match");
  await choose(page, "band", e.band);
  await choose(page, "bandEnd", e.bandEnd);
  await choose(page, "attackerManualId", e.manual);
  await choose(page, "defenderManualId", e.manual);
  await fill(page, { simulations: e.simulations });
  await submit(page, LONG_MS);
  await expect(valueOf(page, "staticEstimateMs")).toContainText(e.staticEstimate);
});

test("第 16 步：战斗矩阵 128 格总览", async ({ page }) => {
  test.setTimeout(LONG_MS);
  const e = expected.step16;
  await open(page, "matrix");
  await setSeed(page, freshSeed());
  await submit(page, LONG_MS);
  await expect(valueOf(page, "totalCells")).toHaveText(e.totalCells);
  const cells = await rows(page, "cells");
  expect(cells).toHaveLength(Number(e.totalCells));
  for (const c of cells) expect(c["verdict"]).toMatch(/^VERDICT_/);
  await recordHash(page);
});

test("第 16 步（格子详情、越线标记、下载）", async ({ page }) => {
  test.fixme(true, "矩阵页只是一张原始单元格表：格子不能点开、越线与阻塞没有可视标记、reportUrl 只是文本没有下载链接（ops 页面待补，C.md C12 进度说明 #7）");
  await open(page, "matrix");
  await submit(page, LONG_MS);
  await expect(page.locator(".page-result [data-cell-id]").first()).toBeVisible();
  await expect(page.locator(".page-result [data-verdict]").first()).toBeVisible();
  await expect(page.locator('.page-result a[href*="report"]')).toBeVisible();
});

test("第 17 步：毕业周期 G1、G2、G3 的有效小时、目标值与强化占比", async ({ page }) => {
  test.setTimeout(LONG_MS);
  const e = expected.step17;
  await open(page, "graduation");
  await setSeed(page, freshSeed());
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
  test.fixme(true, "任务子账（QUEST-MAIN/SIDE/RESERVE 等）的 usedMicro 为空，只有 QUEST 来源账户 56r、不是 42.75r（C.md C12 进度说明 #8）");
  const e = expected.step18;
  await open(page, "ledger");
  await choose(page, "realmId", e.realmId);
  await submit(page);
  const sub = (await rows(page, "lines")).filter((l) => l["parentAccountId"]?.startsWith("BUD-QUEST") && l["resource"] === "LEDGER_RESOURCE_SPIRIT_STONE");
  const used = sub.reduce((n, l) => n + Number(l["usedMicro"] || 0), 0);
  expect(String(used)).toBe(e.questUsedR);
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
    expect(r, `${r["itemId"]} 结论列`).toHaveProperty("meetsTarget");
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
  await setSeed(page, freshSeed());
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
