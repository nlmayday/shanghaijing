import { useSyncExternalStore, type ReactElement, type ReactNode } from "react";
import { t } from "../../i18n";
import "./account.css";

export interface OrientationSource {
  readonly portrait: () => boolean;
  readonly subscribe: (listener: () => void) => () => void;
}

const QUERY = "(orientation: portrait)";

export function browserOrientation(): OrientationSource {
  const media = typeof window.matchMedia === "function" ? window.matchMedia(QUERY) : null;
  return {
    portrait: () => media?.matches ?? window.innerHeight > window.innerWidth,
    subscribe: (listener) => {
      if (media === null) {
        window.addEventListener("resize", listener);
        return () => window.removeEventListener("resize", listener);
      }
      media.addEventListener("change", listener);
      return () => media.removeEventListener("change", listener);
    },
  };
}

interface OrientationGuardProps {
  readonly source: OrientationSource;
  readonly children: ReactNode;
}

// 竖屏时只显示旋转提示，不继续任何操作。
export function OrientationGuard({ source, children }: OrientationGuardProps): ReactElement {
  const portrait = useSyncExternalStore(source.subscribe, source.portrait);
  if (portrait) {
    return (
      <main className="acct-rotate" role="status">
        <span className="acct-rotate__icon" aria-hidden="true" />
        <p>{t("loc.ui.orientation.rotate")}</p>
      </main>
    );
  }
  return <>{children}</>;
}
