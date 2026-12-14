// NPC 交互接到世界数据源（P2-C14）：打开请求是 NpcServiceOpen（带 NPC 实体 ID）；只有 NPC 才走这里；回复从下行收。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EnvelopeSchema } from "../../gen/shj/v1/common_pb";
import { EntityKind, EntityRefSchema } from "../../gen/shj/v1/common_types_pb";
import { NpcServiceMenuSchema } from "../../gen/shj/v1/world_npc_pb";
import type { DownlinkMessage } from "../../net";
import type { KnownPayload } from "../../net/codec";
import { createWorldStore } from "../../state/world";
import { appearance, snapshotEnvelope, TEST_PARAMS } from "../../state/world/testing/fixtures";
import { createNpcSession } from "./npc-session";

const NPC = 42n;
const MONSTER = 7n;

function setup() {
  const store = createWorldStore(TEST_PARAMS);
  const npc = appearance(NPC, 26000, 25000);
  npc.ref = create(EntityRefSchema, { entityId: NPC, kind: EntityKind.NPC });
  store.applyEnvelope(snapshotEnvelope(100, [npc, appearance(MONSTER)]), 0);
  const sent: KnownPayload[] = [];
  const listeners: ((m: DownlinkMessage) => void)[] = [];
  const session = createNpcSession({
    feed: {
      store,
      sendIntent: (p) => (sent.push(p), `req-${sent.length}`),
      subscribeDownlink: (l) => (listeners.push(l), () => undefined),
    },
    walkTo: () => true,
    onChange: () => undefined,
    now: () => 0,
    openTimeoutMs: 5000,
  });
  return { session, sent, listeners };
}

describe("NPC 交互接线", () => {
  it("只有 NPC 算 NPC；怪物与不存在的实体不算", () => {
    const { session } = setup();
    expect(session.isNpc(NPC)).toBe(true);
    expect(session.isNpc(MONSTER)).toBe(false);
    expect(session.isNpc(99n)).toBe(false);
  });

  it("点 NPC 发 NpcServiceOpen，带 NPC 实体 ID；同一请求 ID 的菜单回来进入菜单状态", () => {
    const { session, sent, listeners } = setup();
    session.interaction.click(NPC);
    expect(sent).toHaveLength(1);
    expect(sent[0]?.case).toBe("npcServiceOpen");
    expect(sent[0]?.case === "npcServiceOpen" ? sent[0].value.npcEntityId : 0n).toBe(NPC);
    const menu = create(NpcServiceMenuSchema, { npcEntityId: NPC, npcId: "npc_fx_merchant" });
    const envelope = create(EnvelopeSchema, { requestId: "req-1", payload: { case: "npcServiceMenu", value: menu } });
    for (const l of listeners) l({ kind: "response", requestId: "req-1", envelope: envelope as unknown as DownlinkMessage["envelope"] });
    expect(session.interaction.state().kind).toBe("menu");
  });
});
