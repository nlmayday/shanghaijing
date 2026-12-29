// 点 NPC 打开服务菜单的交互状态机（P2-C14）：不含 React 与 PixiJS，只产出“发请求、走过去、显示菜单或错误”。
// 服务距离是服务端配置（npc_service.distance），客户端不写距离：先发 NpcServiceOpen，回 WORLD_NPC_OUT_OF_RANGE
// 才沿点地移动的同一条路走向 NPC，走路结束（到达或停下、走不过去）等 settleMs 再发一次（服务端按自己的位置严格判距离，
// 移动中它的位置略慢于本地预测，后端 2026-12-29）；仍是 OUT_OF_RANGE 就再走一次、发最后一次，再失败才显示错误。
// 停步点（总指挥 2026-12-29）：这个 NPC 开过菜单、知道服务距离时停在服务距离减 rangeMarginMm 处，不知道时停在 stopShortMm；
// 走到停步点就立刻发，不等 settleMs——等待与第三次只兜底走路中途停下（被挡住）的情况，玩家点 NPC 不感觉到延迟。
// 手动移动、点别处取消在途的打开与走路；NPC 离开可见范围或自己倒下时一切结束。
// 请求发出后 openTimeoutMs 内没有任何回复，转成错误（UNSPECIFIED，文案“没有回应”），面板给重试，不会一直停在加载中。
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import type { NpcServiceMenu } from "../../gen/shj/v1/world_npc_pb";
import type { Envelope } from "../../gen/shj/v1/common_pb";
import type { PositionMm } from "../../state/world/types";

/** 第几次发打开请求：1 点击时，2、3 走过去之后。 */
type Attempt = 1 | 2 | 3;

export type NpcPhase =
  | { readonly kind: "idle" }
  /** attempt 2、3 是走过去之后的再发；shown 表示面板此时显示“加载中”（第一次请求不显示，免得走过去前闪一下）。 */
  | { readonly kind: "opening"; readonly npcId: bigint; readonly requestId: string; readonly attempt: Attempt; readonly shown: boolean }
  /** next 是走完后发第几次（不给为 2）；sendAt 是走完后等服务端位置跟上、到这个时刻再发（等待中才有）。 */
  | { readonly kind: "walking"; readonly npcId: bigint; readonly next?: 3; readonly sendAt?: number }
  | { readonly kind: "menu"; readonly npcId: bigint; readonly menu: NpcServiceMenu }
  | { readonly kind: "error"; readonly npcId: bigint; readonly code: number };

/** 下行消息里交互用得到的部分（net 的 DownlinkMessage 满足它）。 */
export interface NpcDownlink {
  readonly requestId: string;
  readonly envelope: { readonly payload: Envelope["payload"] };
}

export interface NpcInteractionDeps {
  /** 发 NpcServiceOpen，返回请求 ID（回复按它对上）。 */
  send(npcEntityId: bigint): string;
  /** 沿点地移动的路走向这个位置；走不过去返回 false。 */
  walkTo(p: PositionMm): boolean;
  /** NPC 在可见范围里的位置；不在为 null。 */
  positionOf(npcEntityId: bigint): PositionMm | null;
  /** 自己此刻的位置；给了就停在 NPC 跟前（stopShortMm），不给走到 NPC 脚下。 */
  selfPosition?(): PositionMm | null;
  /** 停在离 NPC 多远（毫米，界面参数；要小于服务端的服务距离）。 */
  readonly stopShortMm?: number;
  selfAlive(): boolean;
  onChange(phase: NpcPhase): void;
  /** 单调时钟（毫秒）。 */
  now(): number;
  /** 打开请求等回复的最长时间（毫秒，界面参数）。 */
  readonly openTimeoutMs: number;
  /** 走路中途停下（没走到停步点）时等多久再发（毫秒，界面参数，等服务端位置跟上）；不给为 0。 */
  readonly settleMs?: number;
  /** 知道服务距离时停在离它多近（毫米，界面参数）；不给时只用 stopShortMm。 */
  readonly rangeMarginMm?: number;
  /** 判“走到了停步点”的容差（毫米，界面参数）；不给为 0。 */
  readonly arriveSlackMm?: number;
}

export interface NpcInteraction {
  /** 点到一个 NPC。 */
  click(npcEntityId: bigint): void;
  /** 下行消息（只看在途请求的回复）。 */
  receive(message: NpcDownlink): void;
  /** 走路结束（到达、停下或寻路失败）。 */
  walkEnded(): void;
  /** 手动移动、点别处：取消在途的打开与走路；已显示的菜单与错误不动。 */
  cancel(): void;
  /** 关掉面板。 */
  dismiss(): void;
  /** 每帧：NPC 离开可见范围或自己倒下时结束。 */
  tick(): void;
  state(): NpcPhase;
}

const IDLE: NpcPhase = { kind: "idle" };

/** 沿自己到 NPC 的连线，停在离 NPC stopMm 处（取整毫米）；已经在 stopMm 以内返回 null（不用走）。 */
export function approachPoint(self: PositionMm, npc: PositionMm, stopMm: number): PositionMm | null {
  const dx = npc.xMm - self.xMm;
  const dy = npc.yMm - self.yMm;
  const d = Math.hypot(dx, dy);
  if (d <= stopMm) return null;
  const k = (d - stopMm) / d;
  return { xMm: Math.round(self.xMm + dx * k), yMm: Math.round(self.yMm + dy * k) };
}

export function createNpcInteraction(deps: NpcInteractionDeps): NpcInteraction {
  let phase: NpcPhase = IDLE;
  let wasAlive = deps.selfAlive();
  let sentAt = 0;
  /** 开过菜单的 NPC 的服务距离（毫米，菜单里各服务距离的最小值）。 */
  const reach = new Map<bigint, number>();

  const set = (next: NpcPhase): void => {
    phase = next;
    deps.onChange(next);
  };
  const open = (npcId: bigint, attempt: Attempt, shown: boolean): void => {
    sentAt = deps.now();
    set({ kind: "opening", npcId, requestId: deps.send(npcId), attempt, shown });
  };
  /** 停在离 NPC 多远：知道服务距离时减余量，不知道时 stopShortMm。 */
  const stopFor = (npcId: bigint): number | undefined => {
    const known = reach.get(npcId);
    if (known === undefined || deps.rangeMarginMm === undefined) return deps.stopShortMm;
    return Math.max(0, known - deps.rangeMarginMm);
  };
  /** 走向 NPC，走完发第 next 次；走不过去（或已在停步距离内）直接发。 */
  const walk = (npcId: bigint, next: 2 | 3 = 2): void => {
    const at = deps.positionOf(npcId);
    const self = deps.selfPosition?.() ?? null;
    const stop = stopFor(npcId);
    const target = at !== null && self !== null && stop !== undefined ? approachPoint(self, at, stop) : at;
    if (target !== null && deps.walkTo(target)) set(next === 3 ? { kind: "walking", npcId, next } : { kind: "walking", npcId });
    else open(npcId, next, true);
  };
  /** 走完时是否已在停步点（含一点到达容差）；拿不到位置当作没走到。 */
  const arrived = (npcId: bigint): boolean => {
    const at = deps.positionOf(npcId);
    const self = deps.selfPosition?.() ?? null;
    const stop = stopFor(npcId);
    if (at === null || self === null || stop === undefined) return false;
    return Math.hypot(at.xMm - self.xMm, at.yMm - self.yMm) <= stop + (deps.arriveSlackMm ?? 0);
  };
  const onError = (npcId: bigint, attempt: Attempt, code: number): void => {
    if (code === ErrorCode.WORLD_NPC_OUT_OF_RANGE && attempt < 3) walk(npcId, attempt === 1 ? 2 : 3);
    else set({ kind: "error", npcId, code });
  };
  /** 走完后发下一次：有 settleMs 就先等。 */
  const afterWalk = (p: Extract<NpcPhase, { kind: "walking" }>): void => {
    const settle = arrived(p.npcId) ? 0 : (deps.settleMs ?? 0);
    if (settle <= 0) open(p.npcId, p.next ?? 2, true);
    else set({ ...p, sendAt: deps.now() + settle });
  };

  return {
    click(npcEntityId) {
      if (deps.positionOf(npcEntityId) === null) return;
      const same = phase.kind !== "idle" && phase.npcId === npcEntityId;
      if (same && phase.kind === "opening") return;
      if (same && phase.kind === "walking") {
        walk(npcEntityId);
        return;
      }
      open(npcEntityId, 1, same);
    },
    receive({ requestId, envelope }) {
      if (phase.kind !== "opening" || requestId !== phase.requestId) return;
      const { payload } = envelope;
      if (payload.case === "npcServiceMenu" && payload.value.npcEntityId === phase.npcId) {
        const ranges = payload.value.services.map((x) => x.distanceMm).filter((d) => d > 0);
        if (ranges.length > 0) reach.set(phase.npcId, Math.min(...ranges));
        set({ kind: "menu", npcId: phase.npcId, menu: payload.value });
      }
      else if (payload.case === "error") onError(phase.npcId, phase.attempt, payload.value.code);
    },
    walkEnded() {
      if (phase.kind === "walking" && phase.sendAt === undefined) afterWalk(phase);
    },
    cancel() {
      if (phase.kind === "opening" || phase.kind === "walking") set(IDLE);
    },
    dismiss() {
      if (phase.kind !== "idle") set(IDLE);
    },
    tick() {
      const alive = deps.selfAlive();
      const died = wasAlive && !alive;
      wasAlive = alive;
      if (phase.kind === "idle") return;
      if (died || deps.positionOf(phase.npcId) === null) set(IDLE);
      else if (phase.kind === "walking" && phase.sendAt !== undefined && deps.now() >= phase.sendAt) open(phase.npcId, phase.next ?? 2, true);
      else if (phase.kind === "opening" && deps.now() - sentAt >= deps.openTimeoutMs) set({ kind: "error", npcId: phase.npcId, code: ErrorCode.UNSPECIFIED });
    },
    state: () => phase,
  };
}

/** 交互状态里服务菜单面板此刻要不要显示。 */
export function npcMenuShown(phase: NpcPhase): boolean {
  return phase.kind === "menu" || phase.kind === "error" || (phase.kind === "opening" && phase.shown);
}
