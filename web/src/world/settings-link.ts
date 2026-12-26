// 账号设置与资产会话的连接（P2-C11，P2-B16）。设置窗口在进世界前就建好，资产会话进世界后才有，所以经这里转接：
// attach 接上会话、detach 断开。一次只在途一条 SettingsWrite（同一期望版本的两条会撞版本）；在途时的改动合并
// （同键取最后一次，恢复默认的键取并集），等在途的那条有了结果、且视图版本更新或命令已失败后，按当前版本发出。
// 每次发新命令前收起旧结果：会话对可重试失败会沿用原内容重发，这里要的是新内容。
import type { SettingsView } from "../gen/shj/v1/asset_pb";
import type { AssetSession, CommandPhase } from "../state/asset";
import type { AssetCommandSpec } from "../state/asset/command";
import { settingsWriteSpec, type AccountSettingsWrite } from "../state/asset/settings-commands";

const KEY = settingsWriteSpec({ values: [], resetKeys: [], expectedVersion: 0n }).key;

/** 连接需要的会话能力（由 WorldAssets 的资产会话适配）。 */
export interface SettingsLinkSession {
  readonly settings: () => SettingsView | null;
  /** 设置写命令的状态：在途（发送中或待查询）、成功、失败、没有。 */
  readonly commandState: (key: string) => "active" | "succeeded" | "failed" | "none";
  readonly subscribe: (listener: () => void) => () => void;
  readonly submit: (spec: AssetCommandSpec) => void;
  readonly dismiss: (key: string) => void;
}

export interface SettingsLink {
  readonly view: () => SettingsView | null;
  readonly subscribe: (listener: () => void) => () => void;
  readonly send: (write: AccountSettingsWrite) => void;
  /** 同步中的键（在途与合并中，含恢复默认的键）；状态不变时返回同一数组。 */
  readonly pendingKeys: () => readonly string[];
  readonly attach: (session: SettingsLinkSession) => void;
  readonly detach: () => void;
}

type Pending = { readonly values: AccountSettingsWrite["values"]; readonly resetKeys: readonly string[] };

function merge(a: Pending | null, b: Pending): Pending {
  if (a === null) return b;
  const keys = new Set(b.values.map((v) => v.key));
  return { values: [...a.values.filter((v) => !keys.has(v.key)), ...b.values], resetKeys: [...new Set([...a.resetKeys, ...b.resetKeys])] };
}

export function createSettingsLink(): SettingsLink {
  const listeners = new Set<() => void>();
  let session: SettingsLinkSession | null = null;
  let off: (() => void) | null = null;
  let pending: Pending | null = null;
  let sentAt: bigint | null = null;
  let inflight: readonly string[] = [];
  let keys: readonly string[] = [];
  const keysOf = (w: Pending | null): readonly string[] => (w === null ? [] : [...w.values.map((v) => v.key), ...w.resetKeys]);
  const emit = (): void => {
    const next = [...new Set([...inflight, ...keysOf(pending)])];
    if (next.length !== keys.length || next.some((k, i) => k !== keys[i])) keys = next;
    listeners.forEach((l) => l());
  };

  const fire = (s: SettingsLinkSession, write: Pending): void => {
    const version = s.settings()?.version ?? 0n;
    s.dismiss(KEY);
    sentAt = version;
    inflight = keysOf(write);
    s.submit(settingsWriteSpec({ ...write, expectedVersion: version }));
  };

  /** 在途的那条已了结：失败、或成功且视图版本已越过发送时的版本（成功结果可能先于视图到）。 */
  const settled = (s: SettingsLinkSession): boolean => {
    const state = s.commandState(KEY);
    if (state === "active") return false;
    if (state === "succeeded" && sentAt !== null) return (s.settings()?.version ?? 0n) !== sentAt;
    return true;
  };

  const onSession = (): void => {
    const s = session;
    if (s !== null && sentAt !== null && settled(s)) {
      sentAt = null;
      inflight = [];
      const write = pending;
      pending = null;
      if (write !== null) fire(s, write);
    }
    emit();
  };

  return {
    view: () => session?.settings() ?? null,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    send: (write) => {
      const s = session;
      if (s === null) return;
      if (sentAt !== null) {
        pending = merge(pending, write);
        emit();
        return;
      }
      fire(s, write);
      emit();
    },
    pendingKeys: () => keys,
    attach: (next) => {
      off?.();
      session = next;
      pending = null;
      sentAt = null;
      inflight = [];
      off = next.subscribe(onSession);
      emit();
    },
    detach: () => {
      off?.();
      off = null;
      session = null;
      pending = null;
      sentAt = null;
      inflight = [];
      emit();
    },
  };
}

const STATE_OF: Readonly<Record<CommandPhase, ReturnType<SettingsLinkSession["commandState"]>>> = {
  pending: "active",
  querying: "active",
  success: "succeeded",
  // 可重试失败也按失败处理：连接自己收起它、按新内容重发，不让会话沿用旧内容。
  retryable: "failed",
  rejected: "failed",
  failed: "failed",
};

/** 把资产会话适配成设置连接要的样子。 */
export function linkSessionOf(session: Pick<AssetSession, "get" | "subscribe" | "submit" | "dismiss">): SettingsLinkSession {
  return {
    settings: () => session.get().assets.settings,
    commandState: (key) => {
      const entry = session.get().commands.get(key);
      return entry === undefined ? "none" : STATE_OF[entry.phase];
    },
    subscribe: (l) => session.subscribe(l),
    submit: (spec) => void session.submit(spec),
    dismiss: (key) => session.dismiss(key),
  };
}
