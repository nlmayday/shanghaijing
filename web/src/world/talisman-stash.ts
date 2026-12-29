// 回城失败退还归营符时背包已满：服务端把符转进待领取（后端 2026-12-30 修复，以前这张符直接丢失），
// 主动推一帧资产命令结果：request_id 是服务端派生的 refund:…（客户端没发过，连接层照常交给订阅方），
// operation = ITEM_USE_REFUND、views.kinds_included 含 PENDING_CLAIMS。背包放得下时只刷新背包、不推这帧。
// 视图照常由资产会话应用（未知请求的结果也提交视图）；这里只负责提示（总指挥 2026-12-30 文案）。
import type { CopyKey } from "../i18n";
import type { DownlinkMessage } from "../net";
import { AssetViewKind } from "../gen/shj/v1/asset_pb";
import { AssetOperation } from "../gen/shj/v1/asset_types_pb";

const STASHED_KEY: CopyKey = "loc.ui.recall.talisman_stashed";

export function isTalismanStashed(m: DownlinkMessage): boolean {
  const { payload } = m.envelope;
  if (payload.case !== "assetCommandResult") return false;
  const r = payload.value;
  return r.operation === AssetOperation.ITEM_USE_REFUND && (r.views?.kindsIncluded.includes(AssetViewKind.PENDING_CLAIMS) ?? false);
}

type Subscribe = (listener: (message: DownlinkMessage) => void) => () => void;

/** 退还的归营符转进待领取时调一次 onNotice(文案键)；返回退订。 */
export function watchTalismanStash(subscribe: Subscribe, onNotice: (key: CopyKey) => void): () => void {
  return subscribe((m) => {
    if (isTalismanStashed(m)) onNotice(STASHED_KEY);
  });
}
