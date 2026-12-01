// 只读调试对象（P1-C14）：e2e 断言读实体表、自身、连接状态与死亡 tick，不比截图。
// 只在开发与 devhost 构建里由世界页挂到 window.__shjDebug；正式构建不打包（与调试面板同一开关）。
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { LifeState } from "../gen/shj/v1/world_combat_pb";
import { CorrectionReason } from "../gen/shj/v1/world_pb";

const MM_PER_M = 1000;

interface Pos {
  readonly xMm: number;
  readonly yMm: number;
}

export interface ProbeSelf {
  readonly entityId: bigint;
  readonly name: string;
  readonly position: Pos;
  readonly hp: number;
  readonly hpMax: number;
  readonly lifeState: LifeState;
}

export interface ProbeEntity {
  readonly id: bigint;
  readonly kind: EntityKind;
  readonly name: string;
  readonly templateId: string;
  readonly position: Pos;
  readonly hp: number;
  readonly hpMax: number;
  readonly lifeState: LifeState;
}

export interface ProbeCorrection {
  readonly tick: number;
  readonly reason: CorrectionReason;
  readonly errorMm: number;
  readonly action: "snap" | "smooth";
}

export interface ProbeSource {
  readonly self: () => ProbeSelf | null;
  readonly entities: () => ReadonlyMap<bigint, ProbeEntity>;
  readonly net: () => string;
  /** 本人位置纠正记录（预测器）；没有预测器时不给。 */
  readonly corrections?: () => readonly ProbeCorrection[];
}

export interface ProbeCorrectionView {
  readonly tick: number;
  /** 原因名（BUDGET、JUMP、BLOCKED、OUT_OF_BOUNDS、LAG、DRIFT）。 */
  readonly reason: string;
  readonly errorM: number;
  readonly action: "snap" | "smooth";
}

export interface ProbeSelfView {
  readonly id: string;
  readonly name: string;
  readonly x: number;
  readonly y: number;
  readonly hp: number;
  readonly hpMax: number;
  readonly alive: boolean;
}

export interface ProbeEntityView {
  readonly id: string;
  readonly kind: "player" | "monster" | "other";
  readonly name: string;
  readonly templateId: string;
  readonly x: number;
  readonly y: number;
  readonly hp: number;
  readonly hpMax: number;
  readonly alive: boolean;
}

export interface DebugProbe {
  self(): ProbeSelfView | null;
  entities(): readonly ProbeEntityView[];
  net(): string;
  /** 收到 EntityDied 时由世界会话调用：记下实体与服务端 tick。 */
  recordDeath(id: bigint, tick: number): void;
  deaths(): readonly { readonly id: string; readonly tick: number }[];
  /** 本人位置纠正（第 6 步“被拉回”定位用）。 */
  corrections(): readonly ProbeCorrectionView[];
}

const kindOf = (k: EntityKind): ProbeEntityView["kind"] => (k === EntityKind.PLAYER ? "player" : k === EntityKind.MONSTER ? "monster" : "other");

export function createDebugProbe(src: ProbeSource): DebugProbe {
  const deaths: { id: string; tick: number }[] = [];
  return {
    self() {
      const s = src.self();
      if (s === null) return null;
      return { id: String(s.entityId), name: s.name, x: s.position.xMm / MM_PER_M, y: s.position.yMm / MM_PER_M, hp: s.hp, hpMax: s.hpMax, alive: s.lifeState === LifeState.ALIVE };
    },
    entities() {
      return [...src.entities().values()].map((e) => ({
        id: String(e.id),
        kind: kindOf(e.kind),
        name: e.name,
        templateId: e.templateId,
        x: e.position.xMm / MM_PER_M,
        y: e.position.yMm / MM_PER_M,
        hp: e.hp,
        hpMax: e.hpMax,
        alive: e.lifeState === LifeState.ALIVE,
      }));
    },
    net: () => src.net(),
    recordDeath(id, tick) {
      deaths.push({ id: String(id), tick });
    },
    deaths: () => deaths.map((d) => ({ ...d })),
    corrections: () =>
      (src.corrections?.() ?? []).map((c) => ({ tick: c.tick, reason: CorrectionReason[c.reason] ?? String(c.reason), errorM: c.errorMm / MM_PER_M, action: c.action })),
  };
}
