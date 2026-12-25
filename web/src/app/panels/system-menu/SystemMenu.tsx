// 系统菜单（总指挥 2026-12-02，用户试玩意见：没有退出、换账号、切角色的入口）。
// Esc 在没有可取消的目标和窗口时打开，右下系统按钮也能打开。战斗中返回角色选择、切换账号、退出要二次确认。
import { useState, type KeyboardEvent, type ReactElement } from "react";
import { th } from "../../../i18n/hud";
import { ConfirmDialog } from "../../../ui";
import { Unopened } from "../../../ui/Unopened";
import "./system-menu.css";

export interface SystemMenuProps {
  /** 自己是否在战斗中（服务端下发的自身状态）。 */
  readonly inCombat: boolean;
  readonly onBackToRoster: () => void;
  readonly onSwitchAccount: () => void;
  readonly onSettings: () => void;
  readonly onExit: () => void;
  readonly onClose: () => void;
}

type Leave = "roster" | "switch_account" | "exit";

export function SystemMenu(props: SystemMenuProps): ReactElement {
  const [confirming, setConfirming] = useState<Leave | null>(null);
  const run = (leave: Leave): void => {
    if (leave === "roster") props.onBackToRoster();
    else if (leave === "switch_account") props.onSwitchAccount();
    else props.onExit();
  };
  const ask = (leave: Leave): void => (props.inCombat ? setConfirming(leave) : run(leave));
  // 焦点在菜单里时世界层不处理 Esc（bind-dom 跳过对话框），由菜单自己关；确认框是兄弟节点，它的 Esc 不会冒泡到这里。
  const onKeyDown = (e: KeyboardEvent<HTMLElement>): void => {
    if (e.key === "Escape") props.onClose();
  };
  return (
    <div className="system-menu__scrim" data-testid="system-menu">
      <section className="system-menu" role="dialog" aria-modal="true" aria-label={th("loc.ui.hud.menu.title")} onKeyDown={onKeyDown}>
        <h2 className="system-menu__title">{th("loc.ui.hud.menu.title")}</h2>
        <div className="system-menu__items">
          <MenuItem label={th("loc.ui.hud.menu.resume")} primary autoFocus onPress={props.onClose} />
          <MenuItem label={th("loc.ui.hud.menu.settings")} onPress={props.onSettings} />
          <MenuItem label={th("loc.ui.hud.menu.roster")} onPress={() => ask("roster")} />
          <MenuItem label={th("loc.ui.hud.menu.switch_account")} onPress={() => ask("switch_account")} />
          <MenuItem label={th("loc.ui.hud.menu.exit")} danger onPress={() => ask("exit")} />
          {/* UI-LOGOUT-001 申请注销（30 日冷静期、资产摘要）没有后端：入口照样显示，禁用并标“未开放”。 */}
          <div className="system-menu__unopened" data-testid="system-menu-delete-account">
            <button type="button" className="ui-button ui-button--secondary system-menu__item" data-state="disabled" aria-disabled="true">
              <span>{th("loc.ui.hud.menu.delete_account")}</span>
            </button>
            <Unopened text={th("loc.ui.hud.menu.delete_account_unopened")} />
          </div>
        </div>
      </section>
      {confirming === null ? null : (
        <ConfirmDialog title={th("loc.ui.hud.menu.combat_confirm.title")} confirmLabel={th("loc.ui.hud.menu.combat_confirm.ok")} danger state="idle" onConfirm={() => run(confirming)} onCancel={() => setConfirming(null)}>
          <p>{th("loc.ui.hud.menu.combat_confirm.body")}</p>
        </ConfirmDialog>
      )}
    </div>
  );
}

interface MenuItemProps {
  readonly label: string;
  readonly onPress: () => void;
  readonly primary?: boolean;
  readonly danger?: boolean;
  readonly autoFocus?: boolean;
}

function MenuItem({ label, onPress, primary = false, danger = false, autoFocus = false }: MenuItemProps): ReactElement {
  const variant = primary ? "primary" : danger ? "danger" : "secondary";
  // 本地菜单动作（不是服务器命令），用通用按钮的样式，不带请求锁。
  return (
    <button type="button" className={`ui-button ui-button--${variant} system-menu__item`} data-state="idle" autoFocus={autoFocus} onClick={onPress}>
      <span>{label}</span>
    </button>
  );
}
