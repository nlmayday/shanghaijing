// 打怪与技能的操作：选怪、普攻、按技能快捷键、从技能键拖进取消区。判定只读 HUD 与调试对象。
import { expect, type Page } from "@playwright/test";
import { canvasPoint, debugSelf, dist, entities, hitTarget, pickHostile, selfBars, targetHp, type DebugEntity, type Pos } from "./world";

const DRAG_STEPS = 8;
/** 超过拖出阈值（hud-config.json aimThresholdPx 24，按 HUD 放大系数算，取宽裕值）。 */
const DRAG_OUT_PX = 60;

/** 选一只敌对怪普攻，直到 done() 为真；目标死了就换一只。 */
export async function fightUntil(page: Page, done: () => Promise<boolean>, timeoutMs: number): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  while (!(await done())) {
    if (Date.now() > deadline) throw new Error("打了一段时间也没等到预期结果");
    const t = await targetHp(page);
    if (t === null || t.hp <= 0) {
      await pickHostile(page);
      await hitTarget(page);
    }
    await page.waitForTimeout(300);
  }
}

/** 视野里离自己最近、已经受伤的活怪（被自己打的那只）。 */
export async function nearestDamagedMonster(page: Page): Promise<DebugEntity | undefined> {
  const me = await debugSelf(page);
  return (await entities(page))
    .filter((e) => e.kind === "monster" && e.alive && e.hp < e.hpMax)
    .sort((a, b) => dist(a, me) - dist(b, me))[0];
}

export async function aliveMonstersNear(page: Page, center: Pos, radiusM: number): Promise<readonly DebugEntity[]> {
  return (await entities(page)).filter((e) => e.kind === "monster" && e.alive && dist(e, center) <= radiusM);
}

export function skillKey(page: Page, skillId: string) {
  return page.getByTestId(`skill-key-${skillId}`);
}

/** 技能所在技能位的快捷键（s1 → Digit1）。 */
export async function digitOf(page: Page, skillId: string): Promise<string> {
  const slot = await skillKey(page, skillId).getAttribute("data-slot");
  const n = /^s(\d)$/.exec(slot ?? "")?.[1];
  if (n === undefined) throw new Error(`技能 ${skillId} 不在 1–8 号技能位：${slot}`);
  return `Digit${n}`;
}

export async function waitReady(page: Page, skillId: string, timeoutMs = 20_000): Promise<void> {
  await expect(skillKey(page, skillId)).toHaveAttribute("data-state", "ready", { timeout: timeoutMs });
}

/** 冷却读数（秒）；不在冷却时为 null。 */
export async function cooldownLeft(page: Page, skillId: string): Promise<number | null> {
  // 一次 DOM 查询读完，理由同 targetHp。读数只在键处于 cooldown 状态时渲染：普攻出手的动作锁定（action-locked）
  // 和等服务端回执（pending）优先于冷却，这两段时间读不到，调用方要轮询等它出现，不能读一次就断言。
  return page.evaluate((id) => {
    const cd = document.querySelector(`[data-testid="skill-cd-${id}"]`);
    return cd === null ? null : Number(cd.textContent);
  }, skillId);
}

const CAST_TRIES = 3;
const CAST_WAIT_MS = 3_000;

/**
 * 鼠标指向画布中心偏右（方向类技能朝这个方向），按快捷键放技能，等进入冷却；返回放之前的灵力。
 * 普攻出手的动作锁定期间按键会被挡下（键显示 action-locked），所以按下后没进冷却就等键再可用后重按，最多 3 次。
 */
export async function castByKey(page: Page, skillId: string): Promise<number> {
  const key = skillKey(page, skillId);
  const digit = await digitOf(page, skillId);
  const aim = await canvasPoint(page, 150, 0);
  await page.mouse.move(aim.x, aim.y);
  for (let i = 0; i < CAST_TRIES; i++) {
    await waitReady(page, skillId);
    const mp = (await selfBars(page)).mp;
    await page.keyboard.press(digit);
    const cooled = await expect(key)
      .toHaveAttribute("data-state", "cooldown", { timeout: CAST_WAIT_MS })
      .then(() => true)
      .catch(() => false);
    if (cooled) return mp;
  }
  throw new Error(`按了 ${CAST_TRIES} 次 ${digit}，技能 ${skillId} 都没有进入冷却：${await key.getAttribute("data-state")}`);
}

/** 按住技能键拖出进入指向，再拖进取消区松手。 */
export async function dragToCancel(page: Page, skillId: string): Promise<void> {
  const box = await skillKey(page, skillId).boundingBox();
  if (box === null) throw new Error(`技能键 ${skillId} 不可见`);
  const from = { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  await page.mouse.move(from.x, from.y - DRAG_OUT_PX, { steps: DRAG_STEPS });
  const cancel = page.getByTestId("skill-cancel");
  await expect(cancel).toHaveAttribute("data-active", "true");
  const c = await cancel.boundingBox();
  if (c === null) throw new Error("指向中取消区不可见");
  await page.mouse.move(c.x + c.width / 2, c.y + c.height / 2, { steps: DRAG_STEPS });
  await expect(cancel).toHaveAttribute("data-hover", "true");
  await page.mouse.up();
  await expect(cancel).toHaveAttribute("data-active", "false");
}
