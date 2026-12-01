// 接到资产会话的背包窗口（P2-C01 接线、P2-C03 奖励暂存）：背包视图由资产状态层填充；快照到达前显示加载中。
// 奖励暂存区取自资产视图的暂存条目，领取走资产命令。背包内的移动、拆分、使用等命令随后续任务接入。
import type { ReactElement } from "react";
import { useAssetSnapshot, type AssetSession } from "../../../state/asset";
import { targetBusy } from "../../../state/asset/table";
import { bagViewFromAssets, type BagCatalog } from "./bag-assets";
import { stagingViewFromAssets } from "./bag-staging";
import { BagWindow, type BagWindowProps } from "./BagWindow";
import { RewardStaging } from "./RewardStaging";

export type ConnectedBagWindowProps = Omit<BagWindowProps, "phase" | "bag" | "staging"> & {
  readonly session: AssetSession;
  readonly catalog: BagCatalog;
};

export function ConnectedBagWindow({ session, catalog, ...rest }: ConnectedBagWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const bag = bagViewFromAssets(snapshot.assets, catalog, (id) => targetBusy(snapshot, id));
  const staged = stagingViewFromAssets(snapshot.assets, catalog);
  const bagFull = bag !== null && bag.capacity.used >= bag.capacity.total;
  const staging = staged === null ? undefined : <RewardStaging session={session} view={staged} bagFull={bagFull} />;
  return <BagWindow {...rest} phase={bag === null ? "loading" : "ready"} bag={bag} staging={staging} />;
}
