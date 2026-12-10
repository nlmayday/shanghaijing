import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { TeleportDestinationsViewSchema } from "../../gen/shj/v1/asset_views_pb";
import type { AssetCommand } from "../../gen/shj/v1/asset_pb";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/errors_pb";
import { createTeleportStore, teleportSpec } from "./teleport";
import { createFakeAssetNet } from "./testing/fake-net";

describe("传送目的地视图（P2-C10，S07：服务端下发，客户端只存）", () => {
  it("请求发 teleportDestinationsRequest（带 NPC）；回复按信封请求 ID 对上", () => {
    const net = createFakeAssetNet();
    const store = createTeleportStore(net);
    expect(store.get()).toEqual({ view: null, failed: false });
    store.request(77n);
    const sent = net.sentOf("teleportDestinationsRequest");
    expect(sent[0]?.payload.value).toMatchObject({ npcEntityId: 77n });
    net.deliver({ case: "teleportDestinationsView", value: create(TeleportDestinationsViewSchema, { npcEntityId: 77n, configHash: "c1" }) }, sent[0]?.requestId);
    expect(store.get().view?.configHash).toBe("c1");
  });

  it("别的请求的回复不收；失败（ErrorReply 或结果未知）标为失败，重新请求清掉失败", () => {
    const net = createFakeAssetNet();
    const store = createTeleportStore(net);
    store.request(77n);
    net.deliver({ case: "teleportDestinationsView", value: create(TeleportDestinationsViewSchema, { configHash: "x" }) }, "other");
    expect(store.get().view).toBeNull();
    net.deliver({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.WORLD_NPC_OUT_OF_RANGE }) }, net.sentOf("teleportDestinationsRequest")[0]?.requestId);
    expect(store.get().failed).toBe(true);
    store.request(77n);
    expect(store.get().failed).toBe(false);
    net.issue({ kind: "unknown", requestId: net.sentOf("teleportDestinationsRequest")[1]?.requestId ?? "" } as never);
    expect(store.get().failed).toBe(true);
  });
});

describe("NPC 实体 ID 必填（服务端合同：0 回 1060）", () => {
  it("为 0 时不发请求，直接标为失败", () => {
    const net = createFakeAssetNet();
    const store = createTeleportStore(net);
    store.request(0n);
    expect(net.sentOf("teleportDestinationsRequest")).toHaveLength(0);
    expect(store.get().failed).toBe(true);
  });
});

describe("传送命令（24 §6）", () => {
  it("目的地、费用、币种取自服务端视图，带 NPC；按目的地一个命令键", () => {
    const spec = teleportSpec({ destinationId: "tp_w01_camp", cost: 120n, currencyId: "lingshi", npcEntityId: 77n });
    const cmd = spec.build({ requestId: "r-1", configHash: "cfg-1", clientBuild: "test" }).value as AssetCommand;
    expect(spec.key).toBe("teleport:tp_w01_camp");
    expect(cmd.operation).toBe(AssetOperation.TELEPORT);
    expect(cmd.body.case).toBe("teleport");
    expect(cmd.body.value).toMatchObject({ destinationId: "tp_w01_camp", expectedPrice: 120n, currencyId: "lingshi", npcEntityId: 77n });
  });
});
