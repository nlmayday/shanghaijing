import { describe, expect, it } from "vitest";
import { HitWeight } from "../../gen/shj/v1/world_combat_pb";
import { hitStrengthOf } from "./cues";

describe("受击档位按服务端 hit_weight（P1-S07）", () => {
  it("HEAVY、LIGHT 直接用服务端档位，不再自己判断", () => {
    expect(hitStrengthOf(HitWeight.HEAVY, false, "fx_impact_light")).toBe("heavy");
    expect(hitStrengthOf(HitWeight.LIGHT, true, "fx_impact_light")).toBe("light");
  });

  it("服务端没给（UNSPECIFIED）时退回暴击判断", () => {
    expect(hitStrengthOf(HitWeight.UNSPECIFIED, true, "fx_impact_light")).toBe("heavy");
    expect(hitStrengthOf(HitWeight.UNSPECIFIED, false, "fx_impact_light")).toBe("light");
  });
});
