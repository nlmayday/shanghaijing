// 试玩清单脚本的“玩家”：一个浏览器上下文就是一台设备（设备 ID 存在 localStorage 的 shj.device_id）。
// 甲、乙各自一个上下文；登录走真实登录页，发请求前按 auth-budget.ts 等出限流余量。
import { expect, type APIRequestContext, type Browser, type BrowserContext, type Page } from "@playwright/test";
import { account, type Credentials } from "../tests/accounts";
import { serveLocalDist } from "../tests/local-dist";
import { webBaseURL } from "../tests/targets";
import { playTutorial } from "../tests/tutorial-run";
import { ensureAlive, ensureCharacter } from "../tests/world-entry";
import { recordAuth, waitAuthBudget, watchAuth } from "./auth-budget";

const DEVICE_ID_KEY = "shj.device_id";
/** accounts.ts 接口直调用的设备 ID（与它的 DEVICE 常量一致）。 */
const API_DEVICE = "e2e-accounts";
const VIEWPORT = { width: 1280, height: 720 } as const;
const ENTER_TIMEOUT_MS = 30_000;

/** 固定账号的用途名（accounts.ts 按用途复用，避免每次注册）。 */
export const ROLE_JIA = "p1-jia";
export const ROLE_YI = "p1-yi";

export interface Player {
  readonly device: string;
  readonly context: BrowserContext;
  readonly page: Page;
  /** 断网开关（第 15 步）。 */
  readonly net: NetSwitch;
}

export interface NetSwitch {
  /** 断网：打开 Playwright 的离线开关，并掐断已建立的 WebSocket。 */
  cut(): Promise<void>;
  restore(): Promise<void>;
}

/**
 * Chromium 的离线开关（context.setOffline）只挡新连接，不影响已经建立的 WebSocket（实测开发机上断网 5 秒连接照常）。
 * 所以经 routeWebSocket 转发游戏连接：断网时除打开离线开关外，把转发中的连接两头都关掉、断网期间新连接直接关掉，
 * 客户端看到的就是网络中断后的重连过程。不改页面、不加任何开关，服务端看到的是普通的断线。
 */
async function installNetSwitch(context: BrowserContext): Promise<NetSwitch> {
  let offline = false;
  const live = new Set<() => Promise<void>>();
  await context.routeWebSocket(/.*/, (ws) => {
    if (offline) {
      void ws.close();
      return;
    }
    const server = ws.connectToServer();
    const drop = async (): Promise<void> => {
      live.delete(drop);
      await Promise.allSettled([ws.close(), server.close()]);
    };
    live.add(drop);
    ws.onMessage((m) => {
      if (!offline) server.send(m);
    });
    server.onMessage((m) => {
      if (!offline) ws.send(m);
    });
    ws.onClose(() => void drop());
    server.onClose(() => void drop());
  });
  return {
    async cut() {
      offline = true;
      await context.setOffline(true);
      await Promise.allSettled([...live].map((drop) => drop()));
    },
    async restore() {
      offline = false;
      await context.setOffline(false);
    },
  };
}

/** 开一台“设备”：新的浏览器上下文，设备 ID 固定为 device（同一设备一分钟内认证请求不超过限额）。 */
export async function openDevice(browser: Browser, device: string): Promise<Player> {
  const context = await browser.newContext({ baseURL: webBaseURL(), viewport: VIEWPORT });
  await context.addInitScript(
    ([key, value]) => {
      try {
        window.localStorage.setItem(key, value);
      } catch {
        // 存储不可用时页面自己生成会话内的设备 ID。
      }
    },
    [DEVICE_ID_KEY, device] as const,
  );
  watchAuth(context, device);
  // 设了 SHJ_LOCAL_DIST 时页面与静态资源取本机构建（未设时不做任何事）；启动参数见 tests/local-dist.ts。
  await serveLocalDist(context);
  const net = await installNetSwitch(context);
  return { device, context, page: await context.newPage(), net };
}

/** 确保固定账号有角色（接口直调：一次登录，可能再加一次顶号确认）。必须在该账号的浏览器进世界之前调用，否则会把它顶下线。 */
export async function ensureRoleCharacter(request: APIRequestContext, role: string): Promise<void> {
  await waitAuthBudget(API_DEVICE, 2);
  recordAuth(API_DEVICE, 2);
  await ensureCharacter(request, role);
}

export function credentialsOf(request: APIRequestContext, role: string): Promise<Credentials> {
  return account(request, role);
}

export async function fillLogin(page: Page, c: Credentials): Promise<void> {
  await page.getByLabel("账号名").fill(c.accountName);
  await page.getByLabel("密码", { exact: true }).fill(c.password);
}

/** 打开登录页登录；看到顶号确认时由 takeover 决定是否确认。返回时停在选角页（或顶号确认框，takeover 为 false 时）。 */
export async function loginUI(p: Player, c: Credentials, opts: { readonly takeover: boolean } = { takeover: true }): Promise<"roster" | "takeover"> {
  await waitAuthBudget(p.device, 2);
  await p.page.goto("/");
  await fillLogin(p.page, c);
  await p.page.getByRole("button", { name: "进入游戏" }).click();
  const takeover = p.page.getByRole("button", { name: "确认顶号" });
  const roster = p.page.locator('[data-screen="UI-ROLE-001"]');
  await expect(takeover.or(roster)).toBeVisible();
  if (!(await takeover.isVisible())) return "roster";
  if (!opts.takeover) return "takeover";
  await takeover.click();
  await expect(roster).toBeVisible();
  return "roster";
}

/** 在选角页点“进入游戏”（默认选中最近登录的角色），等 HUD 出现，再打开调试面板（坐标从面板的 data-x、data-y 读）。 */
export async function enterFromRoster(page: Page, timeoutMs = ENTER_TIMEOUT_MS): Promise<void> {
  await page.getByRole("button", { name: "进入游戏" }).first().click();
  await expect(page.getByTestId("hud-self").getByRole("progressbar", { name: "生命" })).toBeVisible({ timeout: timeoutMs });
  await openDebugPanel(page);
}

export async function openDebugPanel(page: Page): Promise<void> {
  if (await page.getByTestId("world-debug").isVisible()) return;
  await page.keyboard.press("Control+Backquote");
  await expect(page.getByTestId("world-debug")).toBeVisible();
}

/** 固定账号的角色进世界：先确保有角色，再登录、选角、进入。 */
export async function enterAs(p: Player, request: APIRequestContext, role: string): Promise<void> {
  await ensureRoleCharacter(request, role);
  await loginUI(p, await credentialsOf(request, role));
  await enterFromRoster(p.page);
  await ensureAlive(p.page);
  // 新角色进世界先走强制教学（P2-C09；P2-C16 按新流程更新）：没走完时 HUD 只放出一部分，先走完；走完的角色直接返回。
  await playTutorial(p.page);
}
