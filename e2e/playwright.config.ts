import { defineConfig } from "@playwright/test";

// 目标地址读环境变量：SHJ_WORKBENCH_URL 直接给出工作台网页地址；
// 没给时用开发机地址 SHJ_DEV_HOST 加 deploy/PORTS.md 里 ops-web 的端口。
const OPS_WEB_PORT = 18010;

function baseURL(): string {
  const direct = process.env["SHJ_WORKBENCH_URL"];
  if (direct) return direct;
  const host = process.env["SHJ_DEV_HOST"];
  if (host) return `http://${host}:${OPS_WEB_PORT}`;
  throw new Error("设置 SHJ_WORKBENCH_URL 或 SHJ_DEV_HOST，指向数值工作台网页");
}

export default defineConfig({
  // tests/ 是 P0 起的用例；p1/、p2/ 是 P1、P2 试玩清单脚本（P1-C14、P2-C16），都由 make e2e 运行。
  testDir: ".",
  testMatch: ["tests/**/*.spec.ts", "p1/**/*.spec.ts", "p2/**/*.spec.ts"],
  // 本次运行的编号（新注册、走完教学的号每次运行只备一次，见 tests/tutorial-run.ts）。
  globalSetup: "./tests/global-setup.ts",
  timeout: 30_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [["list"]],
  use: {
    baseURL: baseURL(),
    // 用本机已装的 Chrome，不下载浏览器。
    channel: "chrome",
    headless: true,
    viewport: { width: 1280, height: 720 },
    // 失败时保留截图与跟踪文件（P0-C12）。
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  outputDir: "test-results",
});
