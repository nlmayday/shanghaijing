import type { ReactElement } from "react";
import { Home } from "../Home";
import { AccountFlow } from "./AccountFlow";
import { getAccountServices } from "./services";

interface AccountEntryProps {
  readonly devPages: boolean;
}

// 首屏入口：启动检查 → 登录或注册 → 登录后的内容（选角界面由 P1-C04 接入，之前先显示原有首页）。
export function AccountEntry({ devPages }: AccountEntryProps): ReactElement {
  const { store, probes, telemetry, now, orientation } = getAccountServices();
  return (
    <AccountFlow store={store} probes={probes} telemetry={telemetry} now={now} orientation={orientation}>
      <Home devPages={devPages} />
    </AccountFlow>
  );
}
