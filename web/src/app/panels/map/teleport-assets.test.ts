import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { TeleportBlockReason, TeleportDestinationSchema, TeleportDestinationsViewSchema } from "../../../gen/shj/v1/asset_views_pb";
import { riskOf, teleportBlockFrom, teleportRowsOf } from "./teleport-assets";

const dest = (over: Parameters<typeof create<typeof TeleportDestinationSchema>>[1] = {}) =>
  create(TeleportDestinationSchema, { destinationId: "tp_hub", nameKey: "loc.map.camp.hub", regionId: "w00", discovered: true, cost: 50n, currencyId: "lingshi", riskId: "safe", blockReason: TeleportBlockReason.NONE, ...over });

describe("传送目的地视图 → 确认框（P2-C10，24 §6）", () => {
  it("费用、名称、风险原样取服务端；目的地 ID 即确认框的营地 ID", () => {
    const view = create(TeleportDestinationsViewSchema, { destinations: [dest({ cost: 173n })] });
    expect(teleportRowsOf(view)).toEqual([
      { destinationId: "tp_hub", cost: 173n, currencyId: "lingshi", block: null, offer: { campId: "tp_hub", destNameKey: "loc.map.camp.hub", costLingshi: 173, risk: "safe", discovered: true } },
    ]);
  });

  it("禁止原因按服务端合并后的结果换成确认框的禁止状态；红名与灰名同一档", () => {
    expect(teleportBlockFrom(TeleportBlockReason.NONE)).toBeNull();
    // 只有 NONE 算能传（总指挥 2026-12-27）：未填与客户端不认得的新原因一律按“暂时不能传送”挡住。
    expect(teleportBlockFrom(TeleportBlockReason.UNSPECIFIED)).toBe("unavailable");
    expect(teleportBlockFrom(99 as TeleportBlockReason)).toBe("unavailable");
    expect(teleportBlockFrom(TeleportBlockReason.NOT_DISCOVERED)).toBe("undiscovered");
    expect(teleportBlockFrom(TeleportBlockReason.IN_COMBAT)).toBe("combat");
    expect(teleportBlockFrom(TeleportBlockReason.RED_NAME)).toBe("pk_limited");
    expect(teleportBlockFrom(TeleportBlockReason.GRAY_NAME)).toBe("pk_limited");
    expect(teleportBlockFrom(TeleportBlockReason.CAVE)).toBe("cave");
    expect(teleportBlockFrom(TeleportBlockReason.EXTRACTING)).toBe("evacuating");
    expect(teleportBlockFrom(TeleportBlockReason.CARRYING_SETTLEMENT_LOOT)).toBe("pending_loot");
    expect(teleportBlockFrom(TeleportBlockReason.MATCH)).toBe("event");
    expect(teleportBlockFrom(TeleportBlockReason.ESCORT)).toBe("escort");
    expect(teleportBlockFrom(TeleportBlockReason.TRADE)).toBe("trade");
    expect(teleportBlockFrom(TeleportBlockReason.MAP_CLOSING)).toBe("map_closing");
    expect(teleportBlockFrom(TeleportBlockReason.NOT_OPEN)).toBe("not_open");
  });

  it("未发现：不管服务端给的禁止原因，确认框都按未发现", () => {
    const [row] = teleportRowsOf(create(TeleportDestinationsViewSchema, { destinations: [dest({ discovered: false, blockReason: TeleportBlockReason.IN_COMBAT })] }));
    expect(row?.offer.discovered).toBe(false);
  });

  it("风险等级 ID：认得的直接用（也认带前缀的写法），认不得的按野外", () => {
    expect(riskOf("huang")).toBe("huang");
    expect(riskOf("risk_xuan")).toBe("xuan");
    expect(riskOf("")).toBe("field");
    expect(riskOf("unknown_risk")).toBe("field");
  });
});
