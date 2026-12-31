import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { CastOutcome, CastStartedSchema, DamageDealtSchema, ShapeKind, SkillResolvedSchema } from "../../gen/shj/v1/world_combat_pb";
import { WorldEventSchema, type WorldEvent } from "../../gen/shj/v1/world_pb";
import { createCueBuilder } from "./cues";
import type { FxPointMm } from "./types";

const SELF = 1n;
const ENEMY = 9n;
const POS: Record<string, FxPointMm> = { "1": { xMm: 1000, yMm: 2000 }, "9": { xMm: 5000, yMm: 2000 } };
const builder = () => createCueBuilder({ selfId: () => SELF, positionOf: (id) => POS[String(id)] ?? null });

const cast = (skillId: string, caster = SELF, target = ENEMY, root = 10n): WorldEvent =>
  create(WorldEventSchema, {
    event: {
      case: "castStarted",
      value: create(CastStartedSchema, {
        rootEventId: root,
        casterEntityId: caster,
        skillId,
        targetEntityId: target,
        windupMs: 800,
        warning: { kind: ShapeKind.CIRCLE, origin: { xMm: 4000, yMm: 2000 }, radiusMm: 2500, facing: { angleMdeg: 90_000 } },
      }),
    },
  });

const resolved = (skillId: string, root = 10n, outcome = CastOutcome.COMMITTED): WorldEvent =>
  create(WorldEventSchema, { event: { case: "skillResolved", value: create(SkillResolvedSchema, { rootEventId: root, casterEntityId: SELF, skillId, outcome }) } });

const damage = (skillId: string, over: { critical?: boolean; target?: bigint } = {}): WorldEvent =>
  create(WorldEventSchema, {
    event: {
      case: "damageDealt",
      value: create(DamageDealtSchema, { rootEventId: 10n, sourceEntityId: SELF, targetEntityId: over.target ?? ENEMY, skillId, damageType: "DIRECT", critical: over.critical ?? false, hpDamage: 100n }),
    },
  });

describe("createCueBuilder", () => {
  it("maps a cast start to a cast cue with the configured key and target point", () => {
    const out = builder().onEvent(cast("qmj_s2"), 7n);
    expect(out.cues).toHaveLength(1);
    const c = out.cues[0];
    expect(c).toMatchObject({ kind: "cast", key: "fx_qmj_cast_dash", sourceId: SELF, serverTick: 7n, hostile: false });
    expect(c?.origin).toEqual(POS["1"]);
    expect(c?.targetPoint).toEqual(POS["9"]);
  });

  it("marks casts by others as hostile", () => {
    const out = builder().onEvent(cast("qmj_s2", ENEMY, SELF), 1n);
    expect(out.cues[0]?.hostile).toBe(true);
  });

  it("gives skills without an entry no cast cue", () => {
    expect(builder().onEvent(cast("mon_boar_charge", ENEMY), 1n).cues).toHaveLength(0);
  });

  it("maps a damage event to an impact cue at the target and a hit reaction", () => {
    const out = builder().onEvent(damage("qmj_s1"), 3n);
    expect(out.cues).toHaveLength(1);
    expect(out.cues[0]).toMatchObject({ kind: "impact", key: "fx_qmj_hit_heavy", targetIds: [ENEMY] });
    expect(out.cues[0]?.origin).toEqual(POS["9"]);
    expect(out.hits).toMatchObject([{ targetId: ENEMY, strength: "heavy" }]);
  });

  it("uses the default hit key for unknown skills and light reaction", () => {
    const out = builder().onEvent(damage("mon_boar_charge"), 3n);
    expect(out.cues[0]?.key).toBe("fx_hit_default");
    expect(out.hits[0]?.strength).toBe("light");
  });

  it("raises a critical hit to the heavy reaction", () => {
    expect(builder().onEvent(damage("qmj_a0", { critical: true }), 3n).hits[0]?.strength).toBe("heavy");
  });

  it("drops cues whose position is unknown but still reports the hit", () => {
    const out = builder().onEvent(damage("qmj_a0", { target: 77n }), 3n);
    expect(out.cues).toHaveLength(0);
    expect(out.hits).toMatchObject([{ targetId: 77n, strength: "light" }]);
  });

  it("starts the zone at commit using the warning geometry and configured duration", () => {
    const b = builder();
    b.onEvent(cast("qmj_q2"), 1n);
    const out = b.onEvent(resolved("qmj_q2"), 2n);
    expect(out.cues).toHaveLength(1);
    expect(out.cues[0]).toMatchObject({ kind: "zone", key: "fx_qmj_q2_zone", durationMs: 3000, area: { radiusMm: 2500 }, origin: { xMm: 4000, yMm: 2000 } });
  });

  it("does not start a zone when the cast was interrupted or the skill has none", () => {
    const b = builder();
    b.onEvent(cast("qmj_q2"), 1n);
    expect(b.onEvent(resolved("qmj_q2", 10n, CastOutcome.INTERRUPTED), 2n).cues).toHaveLength(0);
    b.onEvent(cast("qmj_a1", SELF, ENEMY, 11n), 3n);
    expect(b.onEvent(resolved("qmj_a1", 11n), 4n).cues).toHaveLength(0);
  });
});

describe("动作与打击感事实（P1 v0.1）", () => {
  it("施法开始给出施放者动作时刻，施放提示带离提交还剩的毫秒", () => {
    const out = builder().onEvent(cast("qmj_s1"), 1n);
    expect(out.casts).toEqual([{ kind: "start", casterId: SELF, targetId: ENEMY, skillId: "qmj_s1", windupMs: 800, commitAtMs: 0, recoveryMs: 0, windupRemainingMs: 0, commitAtUnixMs: 0, recoveryEndUnixMs: 0 }]);
    expect(out.cues[0]?.commitInMs).toBe(0);
  });
  it("施法开始带上服务端给的出招动作名（CastStarted.anim），空串不带", () => {
    const ev = cast("w02_tide_m208", ENEMY, SELF);
    if (ev.event.case === "castStarted") ev.event.value.anim = "attack_tide";
    expect(builder().onEvent(ev, 1n).casts[0]).toMatchObject({ kind: "start", skillId: "w02_tide_m208", anim: "attack_tide" });
    expect(builder().onEvent(cast("n02_bolt_m208", ENEMY, SELF), 1n).casts[0]).not.toHaveProperty("anim");
  });

  it("前摇里被打断或取消：施放者收招", () => {
    const b = builder();
    b.onEvent(cast("qmj_s1"), 1n);
    expect(b.onEvent(resolved("qmj_s1", 10n, CastOutcome.INTERRUPTED), 2n).casts).toEqual([{ kind: "cancel", casterId: SELF }]);
    expect(b.onEvent(resolved("qmj_s1", 10n, CastOutcome.COMMITTED), 3n).casts).toEqual([]);
  });

  it("命中事实带来源与暴击标记（顿帧、震屏、后仰据此选参数）", () => {
    const out = builder().onEvent(damage("qmj_a0", { critical: true }), 1n);
    expect(out.hits[0]).toEqual({ targetId: ENEMY, sourceId: SELF, strength: "heavy", critical: true });
  });
});
