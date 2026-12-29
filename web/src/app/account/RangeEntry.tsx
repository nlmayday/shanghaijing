// 本机试验场入口按钮（P1-D15 配套）：登录页右上角的开发用按钮，点了免登录进试验场。只在 __SHJ_RANGE__ 构建里懒加载。
import { useState, type ReactElement } from "react";
import { lookupCopy, t, type CopyKey } from "../../i18n";
import "../../i18n/range-copy";
import { Button } from "../../ui/Button";
import { enterRange } from "./range-entry";
import "./range-entry.css";

export interface RangeEntryProps {
  readonly baseUrl: string;
  readonly clientBuild: string;
  readonly now: () => number;
}

export default function RangeEntry({ baseUrl, clientBuild, now }: RangeEntryProps): ReactElement {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<CopyKey | null>(null);
  const onPress = (): void => {
    setBusy(true);
    setError(null);
    void enterRange({ baseUrl, clientBuild, now }).then((r) => {
      setBusy(false);
      if (!r.ok) setError(r.copyKey);
    });
  };
  return (
    <div className="range-entry" data-testid="range-entry">
      {error === null ? (
        <Button variant="secondary" label={t("loc.ui.range.enter")} onPress={onPress} state={busy ? "pending" : "idle"} />
      ) : (
        <Button variant="secondary" label={t("loc.ui.range.enter")} onPress={onPress} state="error" errorText={lookupCopy(error)} />
      )}
    </div>
  );
}
