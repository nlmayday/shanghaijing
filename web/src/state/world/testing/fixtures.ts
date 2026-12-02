// 测试用下行消息构造器（测试替身，不进正式构建）。
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { EnvelopeSchema, type Envelope } from "../../../gen/shj/v1/common_pb";
import { EntityKind } from "../../../gen/shj/v1/common_types_pb";
import { EffectStateSchema, LifeState } from "../../../gen/shj/v1/world_combat_pb";
import {
  EntityAppearanceSchema,
  EntityMoveSchema,
  MoveState,
  SelfStateSchema,
  SnapshotReason,
  WorldSnapshotSchema,
  WorldTickUpdateSchema,
  type EntityAppearance,
  type EntityMove,
} from "../../../gen/shj/v1/world_pb";
import type { WorldParams } from "../types";

export const TEST_PARAMS: WorldParams = {
  interpolationDelayTicks: 2,
  maxExtrapolationMs: 250,
  maxSamplesPerEntity: 8,
  clockRiseSmoothingPermille: 50,
  maxPendingUpdates: 4,
};

export const SELF_ID = 1n;

export function appearance(id: bigint, xMm = 0, yMm = 0): EntityAppearance {
  return create(EntityAppearanceSchema, {
    ref: { entityId: id, kind: EntityKind.MONSTER },
    name: `e${id}`,
    templateId: "mon_test",
    move: { entityId: id, position: { xMm, yMm }, facing: { angleMdeg: 0 }, state: MoveState.IDLE, speedMmS: 0 },
    lifeState: LifeState.ALIVE,
    hp: 100n,
    hpMax: 100n,
  });
}

export function move(
  id: bigint,
  xMm: number,
  yMm: number,
  state: MoveState = MoveState.WALKING,
  speedMmS = 0,
  angleMdeg = 0,
): EntityMove {
  return create(EntityMoveSchema, {
    entityId: id,
    position: { xMm, yMm },
    facing: { angleMdeg },
    state,
    speedMmS,
  });
}

export function snapshotEnvelope(
  tick: number,
  visible: readonly EntityAppearance[],
  init: MessageInitShape<typeof WorldSnapshotSchema> = {},
): Envelope {
  const snapshot = create(WorldSnapshotSchema, {
    reason: SnapshotReason.ENTER,
    mapId: "map_qh",
    mapInstanceId: "inst-1",
    mapContentHash: "hash-1",
    tickHz: 20,
    serverTimeUnixMs: 1_000_000n,
    self: create(SelfStateSchema, {
      entityId: SELF_ID,
      characterId: "c-1",
      name: "me",
      position: { xMm: 5000, yMm: 6000 },
      facing: { angleMdeg: 90000 },
      lifeState: LifeState.ALIVE,
      hp: 80n,
      hpMax: 100n,
      mp: 40n,
      mpMax: 50n,
      effectiveMoveSpeedMmS: 4200n,
      cooldowns: [{ skillId: "skl_a", readyAtUnixMs: 1_003_000n, totalMs: 3000 }],
      skills: [{ skillId: "skl_a", nameKey: "loc.skill.qmj_a0.name", damageMin: 10n, damageMax: 20n }],
      equippedSkillIds: ["skl_a"],
      effects: [create(EffectStateSchema, { instanceId: 9n, targetEntityId: SELF_ID, statusId: "st_x" })],
    }),
    visible: [...visible],
    ...init,
  });
  return create(EnvelopeSchema, { serverTick: BigInt(tick), payload: { case: "worldSnapshot", value: snapshot } });
}

export function updateEnvelope(tick: number, init: MessageInitShape<typeof WorldTickUpdateSchema> = {}): Envelope {
  const update = create(WorldTickUpdateSchema, init);
  return create(EnvelopeSchema, { serverTick: BigInt(tick), payload: { case: "worldTickUpdate", value: update } });
}
