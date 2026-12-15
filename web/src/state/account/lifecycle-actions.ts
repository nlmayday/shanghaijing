// 角色删除与恢复（P2-B16 客户端）：只在选角屏用到，由账号仓库按需加载，不进登录会话分包（包体积预算，AGENTS.md §6）。
// 口令与再验证令牌只活在 deleteTask 这一次调用里，不进状态。
import type { CharacterDeleteView, CharacterLifecycle } from "../../gen/shj/v1/account_pb";
import type { AccountClient, Result } from "./client";
import type { AccountError } from "./errors";
import type { AccountAction, AccountState, DeleteCharacterInput } from "./store";

/** 账号仓库借给本模块的内部操作（都是同步提交，失败原因写进 operation）。 */
export interface LifecycleCtx {
  readonly client: AccountClient;
  readonly state: () => AccountState;
  readonly commit: (patch: Partial<AccountState>) => void;
  readonly fail: (action: AccountAction, error: AccountError) => false;
  readonly needSession: (action: AccountAction) => boolean;
  readonly applyResult: <T>(action: AccountAction, r: Result<T>, onOk: (v: T) => void) => boolean;
}

const setLifecycle = (ctx: LifecycleCtx, l: CharacterLifecycle | undefined): void => {
  if (l !== undefined) ctx.commit({ lifecycles: { ...ctx.state().lifecycles, [l.characterId]: l } });
};

export async function deleteViewTask(ctx: LifecycleCtx, characterId: string, out: (v: CharacterDeleteView | null) => void): Promise<boolean> {
  if (!ctx.needSession("delete-view")) return false;
  return ctx.applyResult("delete-view", await ctx.client.getDeleteView(characterId), (v) => out(v.view ?? null));
}

export async function deleteTask(ctx: LifecycleCtx, input: DeleteCharacterInput, requestId: string): Promise<boolean> {
  if (!ctx.needSession("delete")) return false;
  const verified = await ctx.client.reverifyIdentity(input.password, input.characterId);
  if (!verified.ok) return ctx.fail("delete", verified.error);
  const r = await ctx.client.deleteCharacter({ characterId: input.characterId, confirmName: input.confirmName, reverifyToken: verified.value.reverifyToken }, requestId);
  return ctx.applyResult("delete", r, (v) => setLifecycle(ctx, v.lifecycle));
}

export async function restoreTask(ctx: LifecycleCtx, characterId: string, requestId: string): Promise<boolean> {
  if (!ctx.needSession("restore")) return false;
  return ctx.applyResult("restore", await ctx.client.restoreCharacter(characterId, requestId), (v) => {
    setLifecycle(ctx, v.lifecycle);
    const roster = ctx.state().roster;
    const back = v.character;
    if (roster.status === "ready" && back) ctx.commit({ roster: { ...roster, characters: roster.characters.map((c) => (c.characterId === back.characterId ? back : c)) } });
  });
}
