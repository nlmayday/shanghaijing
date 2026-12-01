import { describe, expect, it } from "vitest";
import { fxKeysOf, registeredFxKeys } from "./skill-fx";

const SWORD = ["qmj_a0", "qmj_a1", "qmj_a2", "qmj_a3", "qmj_s1", "qmj_s2", "qmj_q1", "qmj_q2"];

describe("skill fx table", () => {
  it("has cast and impact keys for each of the 8 sword skills", () => {
    for (const id of SWORD) {
      const keys = fxKeysOf(id);
      expect(keys, id).toBeDefined();
      expect(keys?.cast, id).toMatch(/^fx_[a-z0-9_]+$/);
      expect(keys?.impact, id).toMatch(/^fx_[a-z0-9_]+$/);
    }
  });

  it("gives the sustained field its zone key and duration", () => {
    expect(fxKeysOf("qmj_q2")?.vfx).toBe("fx_qmj_q2_zone");
    expect(fxKeysOf("qmj_q2")?.zoneMs).toBeGreaterThan(0);
    expect(fxKeysOf("qmj_a1")?.vfx).toBe("");
  });

  it("has no entry for unknown skills", () => {
    expect(fxKeysOf("mon_boar_charge")).toBeUndefined();
  });

  it("lists every distinct non-empty key once", () => {
    const keys = registeredFxKeys();
    expect(new Set(keys).size).toBe(keys.length);
    expect(keys).toContain("fx_qmj_hit_heavy");
    expect(keys).toContain("fx_qmj_q2_zone");
    expect(keys).not.toContain("");
  });
});
