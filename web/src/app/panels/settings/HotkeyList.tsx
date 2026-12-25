// 快捷键列表（P2-C11 只读；UI-SET-002 改键）：动作一列、键位一列。给了键位存储时可改：点键位按钮后按新键，
// 别的动作在用的键两者交换；移动与取消目标（Esc）固定不能改。键位只存这台电脑（同步未开放，总指挥 2026-12-25）。
import { useEffect, useState, useSyncExternalStore, type ReactElement } from "react";
import { Unopened } from "../../../ui/Unopened";
import { tset, tsetMaybe } from "../../../i18n/settings";
import { KEY_ACTIONS, keyLabel, type KeyAction } from "../../keymap/keymap";
import type { KeymapStore } from "../../keymap/keymap-store";
import { SHORTCUT_ROWS, type ShortcutRow } from "./hotkeys";

function actionLabel(id: string): string {
  const skill = /^skill_(\d+)$/u.exec(id);
  if (skill !== null) return tset("loc.ui.settings.hotkeys.action.skill", { n: Number(skill[1]) });
  return tsetMaybe(`loc.ui.settings.hotkeys.action.${id}`) ?? id;
}

const asAction = (id: string): KeyAction | null => KEY_ACTIONS.find((a) => a === id) ?? null;
const CANCEL_CODE = "Escape";

/** 改键结果的说明，显示在刚改的那一行里（at）。 */
type Notice = { readonly at: KeyAction } & ({ readonly kind: "swapped"; readonly action: KeyAction } | { readonly kind: "reserved" | "invalid"; readonly code: string });

function noticeText(n: Notice): string {
  if (n.kind === "swapped") return tset("loc.ui.settings.hotkeys.swapped", { action: actionLabel(n.action) });
  return tset(n.kind === "reserved" ? "loc.ui.settings.hotkeys.reserved" : "loc.ui.settings.hotkeys.invalid", { key: keyLabel(n.code) });
}

/** 等按键期间截下键盘：在 window 捕获阶段拿到，不让世界输入和窗口快捷键再收到。 */
function useKeyCapture(active: boolean, onKey: (code: string) => void): void {
  useEffect(() => {
    if (!active) return undefined;
    const handler = (e: KeyboardEvent): void => {
      e.preventDefault();
      e.stopImmediatePropagation();
      if (!e.repeat) onKey(e.code);
    };
    window.addEventListener("keydown", handler, true);
    return () => window.removeEventListener("keydown", handler, true);
  }, [active, onKey]);
}

function Keys({ codes }: { readonly codes: readonly string[] }): ReactElement {
  return (
    <>
      {codes.map((k) => (
        <kbd key={k} className="settings-keys__key">
          {keyLabel(k)}
        </kbd>
      ))}
    </>
  );
}

function RowExtras({ row, fixed }: { readonly row: ShortcutRow; readonly fixed: boolean }): ReactElement {
  return (
    <>
      {row.id === "move" ? <span className="settings-keys__extra">{tset("loc.ui.settings.hotkeys.move_mouse")}</span> : null}
      {fixed ? <span className="settings-keys__extra">{tset("loc.ui.settings.hotkeys.fixed")}</span> : null}
      {row.comingSoon === true ? <span className="settings-keys__soon">{tset("loc.ui.settings.hotkeys.coming_soon")}</span> : null}
    </>
  );
}

function EditableList({ keymap }: { readonly keymap: KeymapStore }): ReactElement {
  const bindings = useSyncExternalStore(keymap.subscribe, keymap.get);
  const [capturing, setCapturing] = useState<KeyAction | null>(null);
  const [notice, setNotice] = useState<Notice | null>(null);
  useKeyCapture(capturing !== null, (code) => {
    if (capturing === null) return;
    if (code === CANCEL_CODE) {
      setCapturing(null);
      setNotice(null);
      return;
    }
    const r = keymap.rebind(capturing, code);
    if (!r.ok) {
      setNotice({ at: capturing, kind: r.reason, code });
      return;
    }
    setCapturing(null);
    setNotice(r.swapped === null ? null : { at: capturing, kind: "swapped", action: r.swapped });
  });
  return (
    <>
      <p className="settings-keys__sync" data-testid="settings-keys-sync">
        {tset("loc.ui.settings.hotkeys.sync_unopened")}
      </p>
      <table className="settings-keys__table" data-testid="settings-hotkeys">
        <tbody>
          {SHORTCUT_ROWS.map((row) => {
            const action = asAction(row.id);
            const waiting = action !== null && capturing === action;
            return (
              <tr key={row.id} data-action={row.id}>
                <th scope="row" className="settings-keys__action">
                  {actionLabel(row.id)}
                </th>
                <td className="settings-keys__keys">
                  {action === null ? (
                    <Keys codes={row.keys} />
                  ) : (
                    <button type="button" className="settings-keys__bind" aria-pressed={waiting} onClick={() => setCapturing(waiting ? null : action)}>
                      {waiting ? tset("loc.ui.settings.hotkeys.press_key") : bindings[action].map(keyLabel).join(" / ")}
                    </button>
                  )}
                  <RowExtras row={row} fixed={action === null} />
                  {notice !== null && notice.at === action ? (
                    <span className="settings-keys__notice" role="status">
                      {noticeText(notice)}
                    </span>
                  ) : null}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <div className="settings-keys__foot">
        <button type="button" className="ui-button ui-button--secondary settings-keys__reset" onClick={() => keymap.reset()}>
          {tset("loc.ui.settings.hotkeys.reset")}
        </button>
      </div>
    </>
  );
}

function ReadOnlyList(): ReactElement {
  return (
    <>
      <table className="settings-keys__table" data-testid="settings-hotkeys">
        <tbody>
          {SHORTCUT_ROWS.map((row) => (
            <tr key={row.id} data-action={row.id}>
              <th scope="row" className="settings-keys__action">
                {actionLabel(row.id)}
              </th>
              <td className="settings-keys__keys">
                <Keys codes={row.keys} />
                <RowExtras row={row} fixed={false} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <Unopened text={tset("loc.ui.settings.hotkeys.rebind_later")} testId="settings-rebind-unopened" />
    </>
  );
}

export function HotkeyList({ keymap }: { readonly keymap?: KeymapStore }): ReactElement {
  return (
    <section className="settings-keys" aria-label={tset("loc.ui.settings.hotkeys.title")}>
      <h3 className="settings-keys__title">{tset("loc.ui.settings.hotkeys.title")}</h3>
      {keymap === undefined ? <ReadOnlyList /> : <EditableList keymap={keymap} />}
    </section>
  );
}
