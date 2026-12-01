// 奖励暂存区的预览示例（P2-C03，只在开发预览里用）：用一个不连网络的资产会话撑住领取按钮，数据是写死的示例。
import type { ReactElement } from "react";
import { tb } from "../../i18n/bag";
import type { TimerId } from "../../net/connection";
import { createAssetSession, type AssetNet } from "../../state/asset";
import { RewardStaging } from "../panels/bag/RewardStaging";
import type { StagingView } from "../panels/bag/bag-staging";

const off = (): (() => void) => () => undefined;

const OFFLINE_NET: AssetNet = {
  sendIntent: () => "",
  subscribeDownlink: off,
  subscribeIssues: off,
  subscribeState: off,
  getState: () => ({ status: "idle", attempt: 0 }),
};

const SESSION = createAssetSession({
  net: OFFLINE_NET,
  clock: { now: () => 0, setTimeout: () => 0 as TimerId, clearTimeout: () => undefined },
  requestIds: () => "preview",
  clientBuild: "preview",
});

const VIEW: StagingView = {
  entries: [
    { id: "pc-1", source: tb("loc.ui.bag.sample.staging_source1"), grants: [{ name: tb("loc.ui.bag.sample.sword"), amount: "1", bound: true }, { name: tb("loc.ui.bag.sample.lingshi"), amount: "500", bound: false }] },
    { id: "pc-2", source: tb("loc.ui.bag.sample.staging_source2"), grants: [{ name: tb("loc.ui.bag.sample.pill"), amount: "20", bound: true }] },
  ],
};

export function stagingSample(bagFull: boolean): ReactElement {
  return <RewardStaging session={SESSION} view={VIEW} bagFull={bagFull} />;
}
