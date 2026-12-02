import { useEffect, useRef, useState, type ReactElement, type ReactNode } from "react";
import config from "./hud-config.json";

interface ReasonButtonProps {
  readonly label: string;
  readonly icon: ReactNode;
  readonly onPress: () => void;
  /** 有值表示禁用，值就是原因；禁用的按钮仍可点，点了显示原因而不触发 onPress（04_ux/01 §5）。 */
  readonly disabledReason?: string;
  /** 圆形按钮（小地图旁的一列）。 */
  readonly round?: boolean;
}

// HUD 的图标按钮。禁用时用 aria-disabled 而不是 disabled：触屏上点一下就能看到为什么不能用。
export function ReasonButton({ label, icon, onPress, disabledReason, round = false }: ReasonButtonProps): ReactElement {
  const [shown, setShown] = useState<string | null>(null);
  const timer = useRef(0);
  useEffect(() => () => window.clearTimeout(timer.current), []);

  const press = (): void => {
    if (disabledReason === undefined) {
      onPress();
      return;
    }
    setShown(disabledReason);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setShown(null), config.reasonMs);
  };

  return (
    <>
      <button type="button" className="hud-button" data-round={round} aria-label={label} title={disabledReason ?? label} aria-disabled={disabledReason !== undefined} onClick={press}>
        {icon}
      </button>
      {shown !== null ? (
        <span className="hud-reason" data-testid="hud-reason" role="status">
          {shown}
        </span>
      ) : null}
    </>
  );
}
