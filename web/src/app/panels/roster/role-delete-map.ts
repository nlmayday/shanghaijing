// 服务端的角色生命周期与删除视图（account.proto）映射成选角屏用的视图（role-delete-model.ts）。
// 只做形状转换，不判定规则：阻止原因、次数、回收期、能否恢复都照服务端给的。
import type { CharacterDeleteView, CharacterLifecycle } from "../../../gen/shj/v1/account_pb";
import { CharacterLifecycleState, DeleteBlockReason, DeleteNotice, RestoreBlockReason } from "../../../protocol/lifecycle-json";
import type { DeleteBlock, DeleteNote, RoleDeleteView, RoleLifecycle } from "./role-delete-model";

const BLOCK_BY_CODE: ReadonlyMap<number, DeleteBlock> = new Map([
  [DeleteBlockReason.SECT_LEADER, "sect_leader"],
  [DeleteBlockReason.BOUNTY, "bounty"],
  [DeleteBlockReason.VEIN_ROSTER, "vein_roster"],
  [DeleteBlockReason.ONLINE, "online"],
  [DeleteBlockReason.QUOTA, "quota"],
]);

const NOTE_BY_CODE: ReadonlyMap<number, DeleteNote> = new Map([
  [DeleteNotice.MARKET_ESCROW, "market_escrow"],
  [DeleteNotice.DIVIDEND, "dividend"],
]);

function mapKnown<T>(table: ReadonlyMap<number, T>, codes: readonly number[]): T[] {
  return codes.flatMap((c) => {
    const v = table.get(c);
    return v === undefined ? [] : [v];
  });
}

export function toRoleLifecycle(l: CharacterLifecycle): RoleLifecycle {
  if (l.state !== CharacterLifecycleState.PENDING_DELETE) return { state: "active" };
  return {
    state: "pending_delete",
    purgeAtMs: Number(l.purgeAtUnixMs),
    restoreBlock: l.restoreBlock === RestoreBlockReason.NO_SLOT ? "no_slot" : null,
  };
}

export function lifecycleRoles(list: readonly CharacterLifecycle[]): Readonly<Record<string, RoleLifecycle>> {
  return Object.fromEntries(list.map((l) => [l.characterId, toRoleLifecycle(l)]));
}

export function toDeleteView(v: CharacterDeleteView): RoleDeleteView {
  const q = v.quota;
  const next = q === undefined ? 0 : Number(q.nextAvailableAtUnixMs);
  return {
    characterId: v.characterId,
    name: v.name,
    recycleDays: v.recycleDays,
    blocks: mapKnown(BLOCK_BY_CODE, v.blocks),
    notes: mapKnown(NOTE_BY_CODE, v.notices),
    quota: {
      used: q?.used ?? 0,
      limit: q?.limit ?? 0,
      windowDays: q?.windowDays ?? 0,
      nextAvailableAtMs: next > 0 ? next : null,
    },
  };
}
