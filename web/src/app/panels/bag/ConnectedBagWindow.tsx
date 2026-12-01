// 接到资产会话的背包窗口（P2-C01 接线）：背包视图由资产状态层填充；快照到达前显示加载中。
// 背包内的移动、拆分、使用等命令在 P2-C03 用 useAssetCommand 接入。
import type { ReactElement } from "react";
import { useAssetSnapshot, type AssetSession } from "../../../state/asset";
import { targetBusy } from "../../../state/asset/table";
import { bagViewFromAssets, type BagCatalog } from "./bag-assets";
import { BagWindow, type BagWindowProps } from "./BagWindow";

export type ConnectedBagWindowProps = Omit<BagWindowProps, "phase" | "bag"> & {
  readonly session: AssetSession;
  readonly catalog: BagCatalog;
};

export function ConnectedBagWindow({ session, catalog, ...rest }: ConnectedBagWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const bag = bagViewFromAssets(snapshot.assets, catalog, (id) => targetBusy(snapshot, id));
  return <BagWindow {...rest} phase={bag === null ? "loading" : "ready"} bag={bag} />;
}
