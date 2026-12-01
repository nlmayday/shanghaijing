// 设置里的操作项交给世界层（总指挥 2026-12-02 裁决）：左键点地移动、选中后自动普攻。
// 账号项暂存本地（同步即将开放）；值变化时由存储的订阅推过来，只推变了的项，世界循环不每帧读存储。
// 两个确认与自动拾取等有了对应系统再接。
import { settingDef, valueOf } from "../app/panels/settings/settings-model";

export interface WorldControls {
  readonly clickMove: boolean;
  readonly autoAttackOnSelect: boolean;
}

export interface WorldControlsTarget {
  setClickMove(on: boolean): void;
  setAutoAttackOnSelect(on: boolean): void;
}

export interface ControlsSource {
  readonly get: () => Readonly<Record<string, unknown>>;
  readonly subscribe: (listener: () => void) => () => void;
}

export function controlsOf(values: Readonly<Record<string, unknown>>): WorldControls {
  return {
    clickMove: valueOf(settingDef("click_move"), values["click_move"]) === true,
    autoAttackOnSelect: valueOf(settingDef("auto_attack"), values["auto_attack"]) === true,
  };
}

function push(target: WorldControlsTarget, prev: WorldControls | null, next: WorldControls): void {
  if (prev?.clickMove !== next.clickMove) target.setClickMove(next.clickMove);
  if (prev?.autoAttackOnSelect !== next.autoAttackOnSelect) target.setAutoAttackOnSelect(next.autoAttackOnSelect);
}

/** 绑定时推一遍，之后每次设置变化只推变了的项；返回解绑函数。 */
export function bindWorldControls(source: ControlsSource, target: WorldControlsTarget): () => void {
  let current = controlsOf(source.get());
  push(target, null, current);
  return source.subscribe(() => {
    const next = controlsOf(source.get());
    push(target, current, next);
    current = next;
  });
}

/** Tab 或目标按钮选中后是否立即普攻：开关打开、且选中的是敌人。左键点怪走自己的规则，不经过这里。 */
export function shouldAttackOnSelect(enabled: boolean, hostile: boolean): boolean {
  return enabled && hostile;
}
