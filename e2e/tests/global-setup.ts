// 每次 playwright test 运行一次（playwright.config.ts globalSetup）：给本次运行一个编号，worker 继承这个环境变量。
// tutorial-run.ts 按它判断“本次运行新注册、走完教学的号”是否已经备好（worker 在用例失败后重启，内存里的记录会丢）。
export default function globalSetup(): void {
  process.env["SHJ_E2E_RUN"] ??= `run-${Date.now()}`;
}
