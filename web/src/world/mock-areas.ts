// 开发预览 #/world?mock=1&areas=1：在自己身边摆出四种持续地面区域，看 P2-C12 区域样式（总指挥 2026-12-29：
// 毒雾、生息阵等丹修 F03 才能实放，先在这里看；风缚场的伤害区与减速区共用根事件）。只在模拟源里用。
import { create } from "@bufbuild/protobuf";
import { GroundAreaKind, GroundAreaSchema, GroundAreaStance, ShapeKind, WarningShapeSchema, type GroundArea } from "../gen/shj/v1/world_combat_pb";

export function areasFromHash(hash: string): boolean {
  return new URLSearchParams(hash.split("?")[1] ?? "").get("areas") === "1";
}

interface Sample {
  readonly dx: number;
  readonly dy: number;
  readonly radiusMm: number;
  readonly kind: GroundAreaKind;
  readonly stance: GroundAreaStance;
  readonly root: bigint;
  readonly tickMs: number;
  /** 表现键（shape.cue_id）；不给为空。 */
  readonly cue?: string;
}

// 位置相对自己（毫米）：毒雾在左前，治疗在右前，风缚场两块在正前方叠放（减速区大一圈）。
const SAMPLES: readonly Sample[] = [
  { dx: -4500, dy: 1500, radiusMm: 2500, kind: GroundAreaKind.DAMAGE, stance: GroundAreaStance.HOSTILE, root: 801n, tickMs: 1000 },
  { dx: 4500, dy: 1500, radiusMm: 2500, kind: GroundAreaKind.HEAL, stance: GroundAreaStance.FRIENDLY, root: 802n, tickMs: 1000 },
  { dx: 0, dy: -4500, radiusMm: 2000, kind: GroundAreaKind.DAMAGE, stance: GroundAreaStance.HOSTILE, root: 803n, tickMs: 500 },
  { dx: 0, dy: -4500, radiusMm: 3000, kind: GroundAreaKind.SLOW, stance: GroundAreaStance.HOSTILE, root: 803n, tickMs: 0 },
  // 腐灵毒雾的毒雾标记区（服务端 kind 发 SLOW、cue_id 填 fx_zone_poison_field）与普通减速区并排在身后，同一视角对比（总指挥 2026-12-30）。
  { dx: -3000, dy: 5000, radiusMm: 2000, kind: GroundAreaKind.SLOW, stance: GroundAreaStance.HOSTILE, root: 804n, tickMs: 0, cue: "fx_zone_poison_field" },
  { dx: 3000, dy: 5000, radiusMm: 2000, kind: GroundAreaKind.SLOW, stance: GroundAreaStance.HOSTILE, root: 805n, tickMs: 0 },
];

export function mockGroundAreas(at: { readonly xMm: number; readonly yMm: number }, nowMs: number, cycleMs: number): GroundArea[] {
  return SAMPLES.map((s, i) =>
    create(GroundAreaSchema, {
      areaId: 7000n + BigInt(i),
      casterEntityId: 0n,
      shape: create(WarningShapeSchema, { kind: ShapeKind.CIRCLE, origin: { xMm: at.xMm + s.dx, yMm: at.yMm + s.dy }, radiusMm: s.radiusMm, cueId: s.cue ?? "" }),
      startedAtUnixMs: BigInt(nowMs),
      expiresAtUnixMs: BigInt(nowMs + cycleMs),
      kind: s.kind,
      stance: s.stance,
      rootEventId: s.root,
      tickIntervalMs: s.tickMs,
    }),
  );
}
