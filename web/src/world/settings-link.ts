// 账号设置与资产会话的连接（P2-C11，P2-B16）：一次只在途一条 SettingsWrite（规则见 serial-writer.ts）；
// 在途时的改动合并：同键取最后一次，恢复默认的键取并集。
import type { SettingsView } from "../gen/shj/v1/asset_pb";
import type { AssetSession } from "../state/asset";
import type { AssetCommandSpec } from "../state/asset/command";
import { settingsWriteSpec, type AccountSettingsWrite } from "../state/asset/settings-commands";
import { createSerialWriter, writerSessionOf, type WriterCommandState, type WriterSession } from "./serial-writer";

const KEY = settingsWriteSpec({ values: [], resetKeys: [], expectedVersion: 0n }).key;

/** 连接需要的会话能力（由 WorldAssets 的资产会话适配）。 */
export interface SettingsLinkSession {
  readonly settings: () => SettingsView | null;
  /** 设置写命令的状态：在途（发送中或待查询）、成功、失败、没有。 */
  readonly commandState: (key: string) => WriterCommandState;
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

type Pending = Pick<AccountSettingsWrite, "values" | "resetKeys">;

function merge(a: Pending | null, b: Pending): Pending {
  if (a === null) return b;
  const keys = new Set(b.values.map((v) => v.key));
  return { values: [...a.values.filter((v) => !keys.has(v.key)), ...b.values], resetKeys: [...new Set([...a.resetKeys, ...b.resetKeys])] };
}

export function createSettingsLink(): SettingsLink {
  const writer = createSerialWriter<SettingsView, Pending>({
    key: KEY,
    merge,
    spec: (w, expectedVersion) => settingsWriteSpec({ ...w, expectedVersion }),
    keysOf: (w) => [...w.values.map((v) => v.key), ...w.resetKeys],
  });
  const toWriter = (s: SettingsLinkSession): WriterSession<SettingsView> => ({ ...s, view: s.settings });
  return {
    view: writer.view,
    subscribe: writer.subscribe,
    // 期望版本由连接按发送时的视图取，调用方给的不用。
    send: (w) => writer.send({ values: w.values, resetKeys: w.resetKeys }),
    pendingKeys: writer.pendingKeys,
    attach: (s) => writer.attach(toWriter(s)),
    detach: writer.detach,
  };
}

/** 把资产会话适配成设置连接要的样子。 */
export function linkSessionOf(session: Pick<AssetSession, "get" | "subscribe" | "submit" | "dismiss">): SettingsLinkSession {
  const w = writerSessionOf(session, (snap) => snap.assets.settings);
  return { ...w, settings: w.view };
}
