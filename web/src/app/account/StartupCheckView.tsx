import type { ReactElement } from "react";
import { t } from "../../i18n";
import { Button, Frame, StateView } from "../../ui";
import { AccountBrand } from "./AccountBrand";
import { KeyArtBackdrop } from "./KeyArtBackdrop";
import type { StartupFailureKind } from "./startup";
import "./account.css";

export type StartupStep =
  | { readonly step: "idle" }
  | { readonly step: "checking" }
  | { readonly step: "passed" }
  | { readonly step: "failed"; readonly kind: StartupFailureKind };

interface StartupCheckViewProps {
  readonly state: StartupStep;
  readonly onRetry: () => void;
  readonly onReload: () => void;
}

const FAILED_COPY = {
  assets: "loc.ui.startup.failed.assets",
  unavailable: "loc.ui.startup.failed.unavailable",
  maintenance: "loc.ui.startup.failed.maintenance",
  version: "loc.ui.startup.failed.version",
} as const;

function failedBody(kind: StartupFailureKind, onRetry: () => void, onReload: () => void): ReactElement {
  const text = t(FAILED_COPY[kind]);
  if (kind === "maintenance" || kind === "version") {
    const label = kind === "version" ? t("loc.ui.startup.reload") : t("loc.ui.startup.retry");
    return (
      <>
        <StateView state={{ view: "disabled", disabledReason: text }} />
        <Button label={label} state="idle" variant="secondary" onPress={kind === "version" ? onReload : onRetry} />
      </>
    );
  }
  return (
    <>
      <StateView state={{ view: "error", errorText: text }} />
      <Button label={t("loc.ui.startup.retry")} state="idle" variant="secondary" onPress={onRetry} />
    </>
  );
}

function body(state: StartupStep, onRetry: () => void, onReload: () => void): ReactElement {
  switch (state.step) {
    case "idle":
      return <StateView state={{ view: "empty", emptyText: t("loc.ui.startup.idle") }} />;
    case "checking":
      return (
        <>
          <StateView state={{ view: "loading" }} />
          <p className="acct-note">{t("loc.ui.startup.checking")}</p>
        </>
      );
    case "passed":
      return <p className="acct-note">{t("loc.ui.startup.passed")}</p>;
    case "failed":
      return failedBody(state.kind, onRetry, onReload);
  }
}

// UI-ACC-001：加载（检查中）、空（未开始）、正常（通过）、错误（可重试）、禁用（维护、版本不一致，不能继续）。
export function StartupCheckView({ state, onRetry, onReload }: StartupCheckViewProps): ReactElement {
  return (
    <main className="acct-screen" data-screen="UI-ACC-001">
      <KeyArtBackdrop variant="full" />
      <AccountBrand />
      <div className="acct-stage acct-stage--center">
        <Frame variant="glass" className="acct-card">
          {body(state, onRetry, onReload)}
        </Frame>
      </div>
    </main>
  );
}
