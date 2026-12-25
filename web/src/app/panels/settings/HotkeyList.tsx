// 快捷键只读列表：动作一列、键位一列；只显示，不能改（改键在后续阶段）。
import { Unopened } from "../../../ui/Unopened";
import type { ReactElement } from "react";
import { tset, tsetMaybe } from "../../../i18n/settings";
import { keyLabel, SHORTCUT_ROWS, type ShortcutRow } from "./hotkeys";

function actionLabel(row: ShortcutRow): string {
  const skill = /^skill_(\d+)$/u.exec(row.id);
  if (skill !== null) return tset("loc.ui.settings.hotkeys.action.skill", { n: Number(skill[1]) });
  return tsetMaybe(`loc.ui.settings.hotkeys.action.${row.id}`) ?? row.id;
}

export function HotkeyList(): ReactElement {
  return (
    <section className="settings-keys" aria-label={tset("loc.ui.settings.hotkeys.title")}>
      <h3 className="settings-keys__title">{tset("loc.ui.settings.hotkeys.title")}</h3>
      <table className="settings-keys__table" data-testid="settings-hotkeys">
        <tbody>
          {SHORTCUT_ROWS.map((row) => (
            <tr key={row.id} data-action={row.id}>
              <th scope="row" className="settings-keys__action">
                {actionLabel(row)}
              </th>
              <td className="settings-keys__keys">
                {row.keys.map((k) => (
                  <kbd key={k} className="settings-keys__key">
                    {keyLabel(k)}
                  </kbd>
                ))}
                {row.id === "move" ? <span className="settings-keys__extra">{tset("loc.ui.settings.hotkeys.move_mouse")}</span> : null}
                {row.comingSoon === true ? <span className="settings-keys__soon">{tset("loc.ui.settings.hotkeys.coming_soon")}</span> : null}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <Unopened text={tset("loc.ui.settings.hotkeys.rebind_later")} testId="settings-rebind-unopened" />
    </section>
  );
}
