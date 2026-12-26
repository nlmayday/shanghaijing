import { useCallback, useEffect, useState, useSyncExternalStore, type ReactElement } from "react";
import type { CopyKey } from "../../../i18n";
import { ErrorCode } from "../../../protocol/enums";
import type { AccountError, AccountStore } from "../../../state/account";
import type { UiTelemetry } from "../../../telemetry/ui-events";
import { CREATE_SCREEN_ID, CreateCharacterScreen } from "./CreateCharacterScreen";
import { ROSTER_SCREEN_ID, RosterScreen } from "./RosterScreen";
import { DEFAULT_APPEARANCE_PRESET } from "./roster-data";
import { useRoleLifecycle } from "./use-role-lifecycle";
import { TAKEOVER_SCREEN_ID, TakeoverDialog } from "./TakeoverDialog";
import { browserLastCharacterStorage, readLastCharacter, writeLastCharacter } from "./last-character";
import { browserWorldRecoverStorage, takeWorldRecover } from "./world-recover";

export interface RosterPanelProps {
  readonly store: AccountStore;
  readonly telemetry: UiTelemetry;
  readonly now: () => number;
  /** 换到连接票据后调用：上层完成握手、进入世界并收到首个快照后返回；失败带文案键，回选角页提示。 */
  readonly onEnterWorld: (characterId: string) => Promise<EnterOutcome>;
}

export type EnterOutcome = { readonly ok: true } | { readonly ok: false; readonly copyKey: CopyKey };

type View = "roster" | "create";
interface EnterFailure {
  readonly characterId: string;
  readonly error: Pick<AccountError, "copyKey">;
}

function failedError(store: AccountStore, action: string): AccountError | null {
  const op = store.get().operation;
  return op.status === "failed" && op.action === action ? op.error : null;
}

// 登录之后的内容：顶号确认（UI-ACC-004）、角色选择（UI-ROLE-001）与角色创建（UI-ROLE-002）。
const MAP_LOAD_FAILED_KEY = "loc.ui.role.recover_map_load";

export default function RosterPanel({ store, telemetry, now, onEnterWorld }: RosterPanelProps): ReactElement {
  const state = useSyncExternalStore(store.subscribe, store.get);
  const [view, setView] = useState<View>("roster");
  const [selectingId, setSelectingId] = useState<string | null>(null);
  // 跨图加载失败回到选角（P2-C14）：取一次世界页留下的恢复记录，选中该角色、显示失败说明与“重试进入”。
  const [recover] = useState(() => takeWorldRecover(browserWorldRecoverStorage()));
  const [enterFailure, setEnterFailure] = useState<EnterFailure | null>(() => (recover === null ? null : { characterId: recover.characterId, error: { copyKey: MAP_LOAD_FAILED_KEY } }));
  const [staleCreateError, setStaleCreateError] = useState<AccountError | null>(null);
  const { session, roster, operation } = state;
  const roles = useRoleLifecycle(store, now);
  const screen = session.status === "takeover-pending" ? TAKEOVER_SCREEN_ID : view === "create" ? CREATE_SCREEN_ID : ROSTER_SCREEN_ID;

  useEffect(() => {
    if (session.status === "authenticated" && roster.status === "idle") void store.refreshCharacters();
  }, [session.status, roster.status, store]);

  useEffect(() => {
    telemetry.emit({ name: "ui.screen.opened", screen_id: screen, entry: "login", navigation_id: `nav-${now()}` });
    telemetry.emit({ name: "ui.screen.loaded", screen_id: screen, load_ms: 0, state: "ready", cache: "none" });
    // 只在界面切换时发一次。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [screen]);

  const openCreate = useCallback((): void => {
    setStaleCreateError(failedError(store, "create"));
    telemetry.emit({ name: "character.creation.started", entry: "roster", platform: "web", client_event_id: `ce-${now()}` });
    setView("create");
  }, [store, telemetry, now]);

  const create = useCallback(
    async (input: { readonly name: string; readonly classId: string }): Promise<void> => {
      if (await store.createCharacter({ ...input, presetId: DEFAULT_APPEARANCE_PRESET })) setView("roster");
    },
    [store],
  );

  const enter = useCallback(
    async (characterId: string): Promise<void> => {
      setSelectingId(characterId);
      setEnterFailure(null);
      // 等待状态一直保持到进入世界完成：取票据、握手、进入请求、首个快照。
      const ok = await store.selectCharacter(characterId);
      if (ok) {
        const outcome = await onEnterWorld(characterId);
        setSelectingId(null);
        if (outcome.ok) writeLastCharacter(browserLastCharacterStorage(), characterId);
        if (!outcome.ok) setEnterFailure({ characterId, error: { copyKey: outcome.copyKey } });
        return;
      }
      setSelectingId(null);
      const error = failedError(store, "select");
      if (error !== null) setEnterFailure({ characterId, error });
      // 服务端说角色在回收期：本地的生命周期过时了，重新取一次，界面改成回收期与恢复。
      if (error?.code === ErrorCode.CHARACTER_PENDING_DELETE) void store.refreshCharacters();
    },
    [store, onEnterWorld],
  );

  if (session.status === "takeover-pending") {
    const pending = operation.status === "pending" && operation.action === "takeover";
    return (
      <TakeoverDialog
        pending={pending}
        error={failedError(store, "takeover")}
        onConfirm={() => void store.confirmTakeover(true)}
        onCancel={() => void store.confirmTakeover(false)}
      />
    );
  }

  if (view === "create") {
    const error = failedError(store, "create");
    return (
      <CreateCharacterScreen
        openClassIds={roster.status === "ready" ? roster.openClassIds : []}
        pending={operation.status === "pending" && operation.action === "create"}
        error={error === staleCreateError ? null : error}
        onSubmit={(input) => void create(input)}
        onBack={() => setView("roster")}
      />
    );
  }

  return (
    <>
    <RosterScreen
      lifecycle={roles.lifecycle}
      roster={roster}
      selectingId={selectingId}
      enterFailure={enterFailure}
      preferredId={recover?.characterId ?? readLastCharacter(browserLastCharacterStorage())}
      onEnter={(id) => void enter(id)}
      onCreate={openCreate}
      onRetry={() => void store.refreshCharacters()}
      onLogout={() => void store.logout()}
    />
    {roles.dialog}
    </>
  );
}
