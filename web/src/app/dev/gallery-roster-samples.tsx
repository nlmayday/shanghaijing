import type { ReactNode } from "react";
import { t } from "../../i18n";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { makeAccountError, type RosterState } from "../../state/account";
import { CreateCharacterScreen } from "../panels/roster/CreateCharacterScreen";
import { RosterScreen } from "../panels/roster/RosterScreen";
import { character } from "../panels/roster/test-helpers";
import { TakeoverDialog } from "../panels/roster/TakeoverDialog";
import type { SampleState } from "./gallery-samples";

// 选角、创建、顶号确认三个界面的样张：每种状态一个。

const noop = (): void => undefined;
const SAMPLE_LOGIN_MS = Date.UTC(2026, 10, 29, 12, 0);

const ready = (count: number): RosterState => ({
  status: "ready",
  slotCount: 4,
  openClassIds: ["qmj"],
  characters: [character({ id: "c1", name: t("loc.ui.gallery.sample.role_a"), login: SAMPLE_LOGIN_MS }), character({ id: "c2", name: t("loc.ui.gallery.sample.role_b"), node: 2, login: SAMPLE_LOGIN_MS })].slice(0, count),
});

export function rosterSample(state: SampleState): ReactNode {
  let roster: RosterState = ready(1);
  let selectingId: string | null = null;
  switch (state) {
    case "loading":
      roster = { status: "loading" };
      break;
    case "empty":
      roster = ready(0);
      break;
    case "error":
      roster = { status: "error", error: makeAccountError(ErrorCode.UNAVAILABLE, [], true) };
      break;
    case "disabled":
      roster = ready(2);
      selectingId = "c1";
      break;
    default:
      break;
  }
  return (
    <div className="gallery-screen">
      <RosterScreen roster={roster} selectingId={selectingId} enterFailure={null} onEnter={noop} onCreate={noop} onRetry={noop} onLogout={noop} />
    </div>
  );
}

export function createCharacterSample(state: SampleState): ReactNode {
  const base = { openClassIds: ["qmj"], pending: false, error: null, onSubmit: noop, onBack: noop };
  const props =
    state === "loading"
      ? { ...base, pending: true }
      : state === "ready"
        ? { ...base, openClassIds: ["qmj", "bcd"] }
        : state === "error"
          ? { ...base, error: makeAccountError(ErrorCode.CHARACTER_NAME_TAKEN, [], false) }
          : state === "disabled"
            ? { ...base, openClassIds: [] }
            : base;
  return (
    <div className="gallery-screen">
      <CreateCharacterScreen {...props} />
    </div>
  );
}

export function takeoverSample(state: SampleState): ReactNode {
  const error = state === "error" ? makeAccountError(ErrorCode.UNAVAILABLE, [], true) : null;
  const pending = state === "loading" || state === "disabled";
  return (
    <div className="gallery-screen">
      <TakeoverDialog inline pending={pending} error={error} onConfirm={noop} onCancel={noop} />
    </div>
  );
}
