// 调试面板开关。面板本身只在非 production 构建里存在（见 WorldPage 的 __SHJ_DEV_PAGES__）；这里只决定存在时是否显示。
// 两种打开方式（都支持）：URL 带 debug=1（#/world?debug=1 或 ?debug=1），或按 Ctrl+反引号切换。
export interface HotkeyEvent {
  readonly code: string;
  readonly ctrlKey: boolean;
  readonly shiftKey: boolean;
  readonly altKey: boolean;
  readonly metaKey: boolean;
}

const QUERY_KEY = "debug";
const QUERY_ON = "1";
const HOTKEY_CODE = "Backquote";

export function debugRequested(hash: string, search: string): boolean {
  const hashQuery = hash.split("?")[1] ?? "";
  return [new URLSearchParams(search), new URLSearchParams(hashQuery)].some((q) => q.get(QUERY_KEY) === QUERY_ON);
}

export function isDebugHotkey(e: HotkeyEvent): boolean {
  return e.code === HOTKEY_CODE && e.ctrlKey && !e.shiftKey && !e.altKey && !e.metaKey;
}
