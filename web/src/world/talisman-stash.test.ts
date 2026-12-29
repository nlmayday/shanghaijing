// 回城失败退还归营符时背包已满：服务端把符转进待领取，主动推一帧资产命令结果（request_id 是服务端派生的 refund:…，
// 客户端没发过；operation ITEM_USE_REFUND、views 含 PENDING_CLAIMS），客户端据此提示（总指挥 2026-12-30 文案，后端同批）。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EnvelopeSchema } from "../gen/shj/v1/common_pb";
import { AssetCommandResultSchema, AssetResult, AssetViewKind, AssetViewSyncSchema } from "../gen/shj/v1/asset_pb";
import { AssetOperation } from "../gen/shj/v1/asset_types_pb";
import type { DownlinkMessage } from "../net";
import { lookupCopy } from "../i18n";
import "../i18n/locales/zh-CN-world-late";
import { isTalismanStashed, watchTalismanStash } from "./talisman-stash";

const result = (operation: AssetOperation, kinds: readonly AssetViewKind[], withViews = true): DownlinkMessage => ({
  kind: "response",
  requestId: "refund:0123456789abcdef0123456789abcdef",
  envelope: create(EnvelopeSchema, {
    payload: {
      case: "assetCommandResult",
      value: create(AssetCommandResultSchema, {
        requestId: "refund:0123456789abcdef0123456789abcdef",
        operation,
        result: AssetResult.SUCCESS,
        ...(withViews ? { views: create(AssetViewSyncSchema, { full: true, kindsIncluded: [...kinds] }) } : {}),
      }),
    },
  }) as unknown as DownlinkMessage["envelope"],
});

describe("退还的归营符转进待领取", () => {
  it("退还结果且视图含待领取：认出", () => {
    expect(isTalismanStashed(result(AssetOperation.ITEM_USE_REFUND, [AssetViewKind.CONTAINERS, AssetViewKind.PENDING_CLAIMS]))).toBe(true);
  });

  it("退还进了背包（视图只有容器）、别的操作、没带视图：都不算", () => {
    expect(isTalismanStashed(result(AssetOperation.ITEM_USE_REFUND, [AssetViewKind.CONTAINERS]))).toBe(false);
    expect(isTalismanStashed(result(AssetOperation.ITEM_USE, [AssetViewKind.CONTAINERS, AssetViewKind.PENDING_CLAIMS]))).toBe(false);
    expect(isTalismanStashed(result(AssetOperation.ITEM_USE_REFUND, [], false))).toBe(false);
  });

  it("认出时提示“背包已满，归营符已放入待领取。”；退订后不再提示", () => {
    const listeners: ((m: DownlinkMessage) => void)[] = [];
    const notices: string[] = [];
    const off = watchTalismanStash(
      (l) => {
        listeners.push(l);
        return () => listeners.splice(listeners.indexOf(l), 1);
      },
      (key) => notices.push(lookupCopy(key)),
    );
    const deliver = (m: DownlinkMessage): void => [...listeners].forEach((l) => l(m));
    deliver(result(AssetOperation.ITEM_USE_REFUND, [AssetViewKind.CONTAINERS]));
    deliver(result(AssetOperation.ITEM_USE_REFUND, [AssetViewKind.CONTAINERS, AssetViewKind.PENDING_CLAIMS]));
    off();
    deliver(result(AssetOperation.ITEM_USE_REFUND, [AssetViewKind.CONTAINERS, AssetViewKind.PENDING_CLAIMS]));
    expect(notices).toEqual(["背包已满，归营符已放入待领取。"]);
  });
});
