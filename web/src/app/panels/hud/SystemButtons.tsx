import type { ReactElement } from "react";
import { t } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { useHudKeys } from "./hud-keys";
import { Tooltip } from "../../../ui/Tooltip";
import { Slot } from "./HudSlot";
import { SystemIcon, type SystemId } from "./hud-system-icons";
import { SYSTEM_IDS } from "./hud-layout";
import { HudArt, SYSTEM_ICON_ART } from "./HudArt";
import type { HudIconRenderer, HudPhase } from "./hud-types";

/** 布局 ID → 文案段名。 */
const COPY: Readonly<
  Record<
    SystemId,
    | "character"
    | "bag"
    | "skills"
    | "quest"
    | "sect"
    | "friends"
    | "shop"
    | "settings"
  >
> = {
  "sys-character": "character",
  "sys-bag": "bag",
  "sys-skills": "skills",
  "sys-quest": "quest",
  "sys-sect": "sect",
  "sys-friends": "friends",
  "sys-shop": "shop",
  settings: "settings",
};

export type SystemHandlers = Partial<
  Record<(typeof COPY)[SystemId], () => void>
>;

export interface SystemButtonsProps {
  readonly phase: HudPhase;
  /** 已开放的入口：给了回调的按钮可点，没给的置灰并提示“该功能将在后续版本开放”。 */
  readonly handlers: SystemHandlers;
  /** 图标图片（资源清单按 ID 懒加载）；不给或图没到时用线描 SVG。 */
  readonly icon?: HudIconRenderer;
  /** 只显示这几个按钮（强制教学只放出背包时）；不给显示整排。 */
  readonly only?: readonly (typeof SYSTEM_IDS)[number][];
}

interface CellProps {
  readonly id: SystemId;
  readonly onPress: (() => void) | undefined;
  readonly loading: boolean;
  readonly icon: HudIconRenderer | undefined;
}

function SystemCell({ id, onPress, loading, icon }: CellProps): ReactElement {
  const keys = useHudKeys();
  const name = COPY[id];
  // 没有快捷键的按钮（设置齿轮：Esc 归系统菜单，总指挥 2026-12-25）只写名字，不显示键位角标。
  const key = keys.system[id];
  const label = key === "" ? th(`loc.ui.hud.system.name.${name}`) : th(`loc.ui.hud.system.${name}`, { key });
  const disabled = onPress === undefined || loading;
  const reason = loading
    ? th("loc.ui.hud.system.loading")
    : onPress === undefined
      ? t("loc.ui.common.unopened.text")
      : undefined;
  // 图标是按钮主体（约 28 像素）；名字与快捷键、“即将开放”放在悬停提示里（总指挥 2026-12-02）。
  const tip = (
    <>
      <span className="ui-tip__title">
        {label}
      </span>
      {reason !== undefined ? (
        <span className="ui-tip__line">{reason}</span>
      ) : null}
    </>
  );
  return (
    <Slot id={id}>
      <Tooltip block content={tip}>
        <button
          type="button"
          className="hud-sys"
          data-testid={`hud-sys-${name}`}
          data-open={onPress !== undefined}
          aria-label={label}
          aria-disabled={disabled}
          onClick={() => (disabled ? undefined : onPress?.())}
        >
          <span className="hud-sys__glyph">
            <SystemIcon id={id} />
            {icon !== undefined ? (
              <HudArt id={SYSTEM_ICON_ART[id]} slot="sys-icon" icon={icon} />
            ) : null}
          </span>
          <span className="hud-sys__name">
            {th(`loc.ui.hud.system.name.${name}`)}
          </span>
          {key === "" ? null : <span className="hud-sys__key">{key}</span>}
        </button>
      </Tooltip>
    </Slot>
  );
}

// 右下系统按钮（DEC-2026-167）：图标在上、名字与快捷键在下的方形格，8 个一排坐在一个面板里。
// 只有给了回调的入口可用（设置齿轮直接开设置窗口，总指挥 2026-12-25）；其余置灰，悬停提示“即将开放”，点了不触发任何东西。
export function SystemButtons({
  phase,
  handlers,
  icon,
  only,
}: SystemButtonsProps): ReactElement {
  const ids = only === undefined ? SYSTEM_IDS : SYSTEM_IDS.filter((id) => only.includes(id));
  return (
    <div
      className="hud-group"
      role="group"
      aria-label={th("loc.ui.hud.system.label")}
    >
      <Slot id="system-panel" active={false}>
        <div className="hud-sys-panel" aria-hidden="true" />
      </Slot>
      {ids.map((id) => (
        <SystemCell
          key={id}
          id={id}
          onPress={handlers[COPY[id]]}
          loading={phase === "loading"}
          icon={icon}
        />
      ))}
    </div>
  );
}
