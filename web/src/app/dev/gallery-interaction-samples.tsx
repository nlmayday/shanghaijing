import { useState, type ReactElement, type ReactNode } from "react";
import { t } from "../../i18n";
import { ItemSlot, Tooltip, Window } from "../../ui";
import type { SampleState } from "./gallery-samples";

// P1-C19 交互控件样张：提示框（常开预览）、窗口式面板（就地排版）、物品格拖放。

const noop = (): void => undefined;

function tipText(state: SampleState): string {
  switch (state) {
    case "loading":
      return t("loc.ui.common.loading");
    case "empty":
      return t("loc.ui.item.empty_slot");
    case "error":
      return t("loc.ui.item.load_failed");
    case "disabled":
      return t("loc.ui.gallery.sample.no_stone");
    default:
      return t("loc.ui.gallery.sample.sword");
  }
}

export function tooltipSample(state: SampleState): ReactNode {
  return (
    <span className="gallery-tip-host">
      <Tooltip open content={<span className="ui-tip__title">{tipText(state)}</span>}>
        <ItemSlot view={state === "ready" ? "ready" : "empty"} item={{ name: t("loc.ui.gallery.sample.sword"), quality: "bao" }} />
      </Tooltip>
    </span>
  );
}

export function windowSample(state: SampleState): ReactNode {
  const common = { inline: true, title: t("loc.ui.gallery.sample.bag"), initial: { x: 0, y: 0 }, widthU: 240, onClose: noop } as const;
  switch (state) {
    case "loading":
      return <Window {...common} view="loading" />;
    case "empty":
      return <Window {...common} view="empty" emptyText={t("loc.ui.gallery.sample.bag_empty")} />;
    case "error":
      return <Window {...common} view="error" errorText={t("loc.ui.gallery.sample.load_failed")} onRetry={noop} />;
    case "disabled":
      return <Window {...common} view="disabled" disabledReason={t("loc.ui.gallery.sample.in_combat")} />;
    default:
      return <DragDemo />;
  }
}

/** 正常态：窗口里四格，可以把物品在格子之间拖动（只演示交互，不连服务端）。 */
function DragDemo(): ReactElement {
  const [cells, setCells] = useState<readonly (string | null)[]>([t("loc.ui.gallery.sample.sword"), null, null, null]);
  const move = (from: string, to: string): void => {
    const next = [...cells];
    const [a, b] = [Number(from), Number(to)];
    [next[a], next[b]] = [next[b] ?? null, next[a] ?? null];
    setCells(next);
  };
  return (
    <Window inline title={t("loc.ui.gallery.sample.bag")} view="ready" initial={{ x: 0, y: 0 }} widthU={240} onClose={noop}>
      <span className="gallery-row">
        {cells.map((name, i) =>
          name === null ? (
            <ItemSlot key={i} view="empty" slotId={String(i)} onMoveItem={move} />
          ) : (
            <ItemSlot key={i} view="ready" item={{ name, quality: "bao" }} slotId={String(i)} onMoveItem={move} />
          ),
        )}
      </span>
    </Window>
  );
}
