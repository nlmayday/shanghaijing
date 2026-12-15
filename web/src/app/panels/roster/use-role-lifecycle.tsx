// 选角屏的删除与恢复接线（P2-B16 客户端）：把账号状态层的生命周期、删除视图、删除与恢复命令接到 RosterScreen 与对话框。
// 对话框与命令状态只放在这里；密码只经 onConfirm 交给状态层，不在这里留存。
import { useCallback, useMemo, useState, useSyncExternalStore, type ReactElement } from "react";
import { lookupCopy } from "../../../i18n";
import type { AccountAction, AccountStore } from "../../../state/account";
import { RoleDeleteHost, type DeleteDialogPhase } from "./RoleDeleteHost";
import { lifecycleRoles, toDeleteView } from "./role-delete-map";
import type { RoleCommand } from "./role-delete-model";
import type { RosterLifecycle } from "./RosterScreen";

const IDLE: RoleCommand = { state: "idle" };

interface OpenDialog {
  readonly characterId: string;
  readonly dialog: DeleteDialogPhase;
}

/** 最近一次失败操作的错误文案；不是该操作的失败时给兜底文案。 */
function failureText(store: AccountStore, action: AccountAction): string {
  const op = store.get().operation;
  return lookupCopy(op.status === "failed" && op.action === action ? op.error.copyKey : "loc.err.unknown");
}

export interface RoleLifecycleWiring {
  readonly lifecycle: RosterLifecycle;
  readonly dialog: ReactElement | null;
}

export function useRoleLifecycle(store: AccountStore, now: () => number): RoleLifecycleWiring {
  const lifecycles = useSyncExternalStore(store.subscribe, () => store.get().lifecycles);
  const [open, setOpen] = useState<OpenDialog | null>(null);
  const [deleteCmd, setDeleteCmd] = useState<RoleCommand>(IDLE);
  const [restoring, setRestoring] = useState<Readonly<Record<string, RoleCommand>>>({});

  const load = useCallback(
    async (characterId: string): Promise<void> => {
      setOpen({ characterId, dialog: { phase: "loading" } });
      const view = await store.loadDeleteView(characterId);
      setOpen((cur) => {
        if (cur === null || cur.characterId !== characterId) return cur;
        const dialog: DeleteDialogPhase =
          view === null ? { phase: "error", errorText: failureText(store, "delete-view") } : { phase: "ready", view: toDeleteView(view) };
        return { characterId, dialog };
      });
    },
    [store],
  );

  const onDelete = useCallback(
    (characterId: string): void => {
      setDeleteCmd(IDLE);
      void load(characterId);
    },
    [load],
  );

  const confirmDelete = useCallback(
    async (characterId: string, requestId: string, password: string): Promise<void> => {
      setDeleteCmd({ state: "pending" });
      const ok = await store.deleteCharacter({ characterId, confirmName: nameOf(open), password }, requestId);
      if (ok) {
        setOpen(null);
        setDeleteCmd(IDLE);
      } else {
        setDeleteCmd({ state: "error", errorText: failureText(store, "delete") });
      }
    },
    [store, open],
  );

  const onRestore = useCallback(
    async (characterId: string, requestId: string): Promise<void> => {
      setRestoring((r) => ({ ...r, [characterId]: { state: "pending" } }));
      const ok = await store.restoreCharacter(characterId, requestId);
      setRestoring((r) => ({ ...r, [characterId]: ok ? IDLE : { state: "error", errorText: failureText(store, "restore") } }));
    },
    [store],
  );

  const lifecycle = useMemo<RosterLifecycle>(
    () => ({ roles: lifecycleRoles(Object.values(lifecycles)), restoring, now, onDelete, onRestore: (id, rid) => void onRestore(id, rid) }),
    [lifecycles, restoring, now, onDelete, onRestore],
  );

  const dialog =
    open === null ? null : (
      <RoleDeleteHost
        dialog={open.dialog}
        command={deleteCmd}
        onRetry={() => void load(open.characterId)}
        onConfirm={(id, rid, pw) => void confirmDelete(id, rid, pw)}
        onCancel={() => setOpen(null)}
      />
    );
  return { lifecycle, dialog };
}

/** 确认的角色名：服务端视图里的名字（对话框已核对玩家输入与它完全一致）。 */
function nameOf(open: OpenDialog | null): string {
  return open !== null && open.dialog.phase === "ready" ? open.dialog.view.name : "";
}
