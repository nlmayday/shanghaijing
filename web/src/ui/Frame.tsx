import { createElement, type HTMLAttributes, type ReactElement, type ReactNode } from "react";
import { PanelCorners } from "./PanelCorners";
import "./panel.css";

type FrameTag = "div" | "section" | "li" | "header" | "aside";

interface FrameProps extends Omit<HTMLAttributes<HTMLElement>, "className"> {
  readonly as?: FrameTag;
  /** solid：实底；glass：压在插画或世界画面上的半透明底；login：登录面板（方案 C 参考单：135° 渐变、2 单位金边、圆角 16）。 */
  readonly variant?: "solid" | "glass" | "login";
  /** 选中或强调：金描边加辉光。 */
  readonly active?: boolean;
  readonly className?: string;
  readonly children?: ReactNode;
  readonly "data-testid"?: string;
}

// 无标题栏的面板框：与 Panel 同一套材质（渐变底、云纹、古铜描边、角饰）。登录卡、角色卡、HUD 框都用它。
export function Frame({ as = "div", variant = "solid", active = false, className, children, ...rest }: FrameProps): ReactElement {
  const cls = ["ui-frame", variant === "glass" ? "ui-frame--glass" : variant === "login" ? "ui-frame--login" : null, active ? "ui-frame--active" : null, className ?? null]
    .filter((c): c is string => c !== null)
    .join(" ");
  return createElement(as, { ...rest, className: cls }, children, createElement(PanelCorners, { key: "corners" }));
}
