// 角色删除与恢复的五个账号接口（P2-B16）：请求体在这里组装，由账号客户端按需加载，不进登录会话分包。
import type { MessageInit, MessageSpec } from "../../protocol/json-codec";
import * as L from "../../protocol/lifecycle-json";
import type { AccountClient, AccountClientDeps, Result } from "./client";

export type CallFn = <I, O>(method: string, reqSpec: MessageSpec<I>, resSpec: MessageSpec<O>, init: MessageInit<I>, authed: boolean) => Promise<Result<O>>;

export type LifecycleMethods = Pick<AccountClient, "listCharacterLifecycles" | "getDeleteView" | "reverifyIdentity" | "deleteCharacter" | "restoreCharacter">;

/** requestId 由调用方先取好（保持与调用顺序一致），这里只组装与发送。 */
export function lifecycleCalls(call: CallFn, deps: Pick<AccountClientDeps, "deviceId">, requestId: string): LifecycleMethods {
  return {
    listCharacterLifecycles: () => call("ListCharacterLifecycles", L.ListCharacterLifecyclesRequestSpec, L.ListCharacterLifecyclesResponseSpec, {}, true),
    getDeleteView: (characterId) => call("GetCharacterDeleteView", L.GetCharacterDeleteViewRequestSpec, L.GetCharacterDeleteViewResponseSpec, { characterId }, true),
    reverifyIdentity: (password, characterId) =>
      call("ReverifyIdentity", L.ReverifyIdentityRequestSpec, L.ReverifyIdentityResponseSpec, { requestId, password, purpose: L.ReverifyPurpose.DELETE_CHARACTER, characterId, deviceId: deps.deviceId() }, true),
    deleteCharacter: (input) =>
      call("DeleteCharacter", L.DeleteCharacterRequestSpec, L.DeleteCharacterResponseSpec, { requestId, characterId: input.characterId, confirmName: input.confirmName, reverifyToken: input.reverifyToken }, true),
    restoreCharacter: (characterId) => call("RestoreCharacter", L.RestoreCharacterRequestSpec, L.RestoreCharacterResponseSpec, { requestId, characterId }, true),
  };
}
