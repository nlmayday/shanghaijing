import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { GroundWarningReason, GroundWarningSchema } from "../../gen/shj/v1/world_combat_pb";
import { groundWarningViews } from "./ground-warnings";

// 非技能伤害区域的地面预警（P2-C23，S07d）：从 starts_at 显示到 lands_at，按服务端时刻换算，到点自己撤；只按形状画，不按怪物或词缀分支。
const warn = (id: bigint, starts: number, lands: number) =>
  create(GroundWarningSchema, { warningId: id, shape: { cueId: "fx_telegraph_circle" }, sourceEntityId: 7n, reason: GroundWarningReason.AFFIX_RIFT, startsAtUnixMs: BigInt(starts), landsAtUnixMs: BigInt(lands) });

describe("地面预警的显示", () => {
  it("开始到生效之间显示，进度按服务端时刻；剩余时间到 lands_at", () => {
    const views = groundWarningViews(new Map([[1n, warn(1n, 10_000, 11_000)]]), 10_250);
    expect(views).toHaveLength(1);
    expect(views[0]).toMatchObject({ warningId: 1n, sourceId: 7n, cueId: "fx_telegraph_circle", progress: 0.25, remainingMs: 750, windupMs: 1000 });
  });

  it("还没到开始时刻、已过生效时刻都不显示", () => {
    const map = new Map([
      [1n, warn(1n, 10_000, 11_000)],
      [2n, warn(2n, 5_000, 5_600)],
    ]);
    expect(groundWarningViews(map, 9_000)).toEqual([]);
    expect(groundWarningViews(map, 11_000)).toEqual([]);
  });

  it("没有形状的不画", () => {
    const w = create(GroundWarningSchema, { warningId: 3n, startsAtUnixMs: 0n, landsAtUnixMs: 1000n });
    expect(groundWarningViews(new Map([[3n, w]]), 500)).toEqual([]);
  });
});
