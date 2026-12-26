// 一次只在途一条的资产写命令（P2-B16 的设置与快捷栏布局共用）。窗口在进世界前就建好、资产会话进世界后才有，所以经这里转接：
// attach 接上会话、detach 断开。同一期望版本的两条会撞版本，所以在途时的改动先合并，等在途的那条了结
// （失败，或成功且视图版本已越过发送时的版本：成功结果可能先于视图到）后按当前版本发出。
// 每次发新命令前收起旧结果：会话对可重试失败会沿用原内容重发，这里要的是新内容。
import type { AssetSession, AssetSnapshot, CommandPhase } from "../state/asset";
import type { AssetCommandSpec } from "../state/asset/command";

export type WriterCommandState = "active" | "succeeded" | "failed" | "none";

/** 写连接需要的会话能力；view 是这类命令对应的视图（带版本）。 */
export interface WriterSession<V extends { readonly version: bigint }> {
  readonly view: () => V | null;
  readonly commandState: (key: string) => WriterCommandState;
  readonly subscribe: (listener: () => void) => () => void;
  readonly submit: (spec: AssetCommandSpec) => void;
  readonly dismiss: (key: string) => void;
}

export interface SerialWriter<V extends { readonly version: bigint }, W> {
  readonly view: () => V | null;
  readonly subscribe: (listener: () => void) => () => void;
  readonly send: (write: W) => void;
  /** 同步中的键（在途与合并中）；状态不变时返回同一数组。 */
  readonly pendingKeys: () => readonly string[];
  readonly attach: (session: WriterSession<V>) => void;
  readonly detach: () => void;
}

export interface SerialWriterOptions<W> {
  /** 会话里的命令键（同一按钮键）。 */
  readonly key: string;
  /** 在途时的新改动与已合并的改动合并。 */
  readonly merge: (pending: W | null, next: W) => W;
  readonly spec: (write: W, expectedVersion: bigint) => AssetCommandSpec;
  /** 一次写涉及的键（给“同步中”标记）；不给时为空。 */
  readonly keysOf?: (write: W) => readonly string[];
}

export function createSerialWriter<V extends { readonly version: bigint }, W>(opts: SerialWriterOptions<W>): SerialWriter<V, W> {
  const listeners = new Set<() => void>();
  let session: WriterSession<V> | null = null;
  let off: (() => void) | null = null;
  let pending: W | null = null;
  let sentAt: bigint | null = null;
  let inflight: readonly string[] = [];
  let keys: readonly string[] = [];
  const keysOf = (w: W | null): readonly string[] => (w === null ? [] : (opts.keysOf?.(w) ?? []));
  const emit = (): void => {
    const next = [...new Set([...inflight, ...keysOf(pending)])];
    if (next.length !== keys.length || next.some((k, i) => k !== keys[i])) keys = next;
    listeners.forEach((l) => l());
  };
  const reset = (): void => {
    pending = null;
    sentAt = null;
    inflight = [];
  };

  const fire = (s: WriterSession<V>, write: W): void => {
    const version = s.view()?.version ?? 0n;
    s.dismiss(opts.key);
    sentAt = version;
    inflight = keysOf(write);
    s.submit(opts.spec(write, version));
  };

  const settled = (s: WriterSession<V>): boolean => {
    const state = s.commandState(opts.key);
    if (state === "active") return false;
    if (state === "succeeded" && sentAt !== null) return (s.view()?.version ?? 0n) !== sentAt;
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
    view: () => session?.view() ?? null,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    send: (write) => {
      const s = session;
      if (s === null) return;
      if (sentAt !== null) pending = opts.merge(pending, write);
      else fire(s, write);
      emit();
    },
    pendingKeys: () => keys,
    attach: (next) => {
      off?.();
      session = next;
      reset();
      off = next.subscribe(onSession);
      emit();
    },
    detach: () => {
      off?.();
      off = null;
      session = null;
      reset();
      emit();
    },
  };
}

const STATE_OF: Readonly<Record<CommandPhase, WriterCommandState>> = {
  pending: "active",
  querying: "active",
  success: "succeeded",
  // 可重试失败也按失败处理：写连接自己收起它、按新内容重发，不让会话沿用旧内容。
  retryable: "failed",
  rejected: "failed",
  failed: "failed",
};

/** 把资产会话适配成写连接要的样子；viewOf 从快照里取这类命令对应的视图。 */
export function writerSessionOf<V extends { readonly version: bigint }>(
  session: Pick<AssetSession, "get" | "subscribe" | "submit" | "dismiss">,
  viewOf: (snapshot: AssetSnapshot) => V | null,
): WriterSession<V> {
  return {
    view: () => viewOf(session.get()),
    commandState: (key) => {
      const entry = session.get().commands.get(key);
      return entry === undefined ? "none" : STATE_OF[entry.phase];
    },
    subscribe: (l) => session.subscribe(l),
    submit: (spec) => void session.submit(spec),
    dismiss: (key) => session.dismiss(key),
  };
}
