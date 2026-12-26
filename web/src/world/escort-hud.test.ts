// P2-A18 护送的 HUD 提示：只用服务端下发的状态与绝对时刻，客户端不判断距离、不自己倒计时到放弃。
import { describe, expect, it } from "vitest";
import { EscortEnd, EscortState } from "../gen/shj/v1/world_progress_pb";
import hudConfig from "../app/panels/hud/hud-config.json";
import type { EscortView } from "../state/world/types";
import { escortHudOf } from "./escort-hud";

const view = (over: Partial<EscortView> = {}): EscortView => ({
  escortEntityId: 50n,
  escortId: "esc_sq101",
  mechanicEventId: "obj_1",
  state: EscortState.FOLLOWING,
  abandonAtUnixMs: 0,
  endReason: EscortEnd.UNSPECIFIED,
  checkpointsReached: 1,
  checkpointCount: 3,
  atUnixMs: 1_000_000,
  ...over,
});

describe("护送提示", () => {
  it("没有护送、或时钟未知时不显示", () => {
    expect(escortHudOf(null, 1_000_000)).toBeNull();
    expect(escortHudOf(view(), null)).toBeNull();
  });

  it("跟随中显示进度；离太远（放弃时刻非 0）显示剩余秒数，向上取整、不小于 0", () => {
    expect(escortHudOf(view(), 1_000_000)).toEqual({ phase: "following", reached: 1, count: 3, leftS: 0, end: null });
    expect(escortHudOf(view({ abandonAtUnixMs: 1_009_200 }), 1_000_000)).toMatchObject({ phase: "too_far", leftS: 10 });
    expect(escortHudOf(view({ abandonAtUnixMs: 1_000_000 }), 1_005_000)).toMatchObject({ phase: "too_far", leftS: 0 });
  });

  it("等你、退回检查点各自一种提示", () => {
    expect(escortHudOf(view({ state: EscortState.WAITING }), 1_000_000)?.phase).toBe("waiting");
    expect(escortHudOf(view({ state: EscortState.RECOVERING }), 1_000_000)?.phase).toBe("recovering");
  });

  it("结束提示带原因，显示 escortEndShowMs 后消失", () => {
    const ended = view({ state: EscortState.ENDED, endReason: EscortEnd.ABANDONED_TOO_FAR });
    expect(escortHudOf(ended, 1_000_000)).toMatchObject({ phase: "ended", end: "abandoned_too_far" });
    expect(escortHudOf(ended, 1_000_000 + hudConfig.escortEndShowMs)).toBeNull();
    expect(escortHudOf(view({ state: EscortState.ENDED, endReason: EscortEnd.SUCCESS }), 1_000_000)?.end).toBe("success");
    expect(escortHudOf(view({ state: EscortState.ENDED, endReason: EscortEnd.ESCORTER_DIED }), 1_000_000)?.end).toBe("escorter_died");
    expect(escortHudOf(view({ state: EscortState.ENDED, endReason: EscortEnd.OBJECTIVE_GONE }), 1_000_000)?.end).toBe("objective_gone");
  });

  it("未知状态不显示", () => {
    expect(escortHudOf(view({ state: EscortState.UNSPECIFIED }), 1_000_000)).toBeNull();
  });
});
