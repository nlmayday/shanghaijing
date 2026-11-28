import { useEffect, useState, type ReactElement } from "react";
import { parseLicenses, type LicenseRow } from "../../../assets/licenses";
import { LICENSES_FILE, PACK_BASE } from "../../../assets/runtime";
import { t } from "../../../i18n";
import { Panel } from "../../../ui";
import "./credits.css";

type Load = { readonly view: "loading" } | { readonly view: "error" } | { readonly view: "ready"; readonly rows: readonly LicenseRow[] };

// 版权信息页：数据来自 ASSET_LICENSES.csv 的构建产物 packs/licenses.json（AGENTS.md §8）。
export default function CreditsPanel(): ReactElement {
  const [load, setLoad] = useState<Load>({ view: "loading" });
  useEffect(() => {
    let alive = true;
    fetch(`${PACK_BASE}${LICENSES_FILE}`, { cache: "no-cache" })
      .then((res) => (res.ok ? res.json() : Promise.reject(new Error(`http ${res.status}`))))
      .then((raw: unknown) => alive && setLoad({ view: "ready", rows: parseLicenses(raw) }))
      .catch((err: unknown) => {
        console.warn("[credits] load failed", err);
        if (alive) setLoad({ view: "error" });
      });
    return () => {
      alive = false;
    };
  }, []);

  const title = t("loc.ui.credits.title");
  const back = () => {
    window.location.hash = "#/";
  };
  if (load.view === "loading") return <Panel title={title} view="loading" onClose={back} />;
  if (load.view === "error") return <Panel title={title} view="error" errorText={t("loc.ui.credits.load_failed")} onClose={back} />;
  if (load.rows.length === 0) return <Panel title={title} view="empty" emptyText={t("loc.ui.credits.empty")} onClose={back} />;
  return (
    <Panel title={title} view="ready" onClose={back}>
      <dl className="credits">
        {load.rows.map((row) => (
          <div key={row.resourceId} className="credits__row">
            <dt className="credits__id">{row.resourceId}</dt>
            <dd className="credits__field">
              {t("loc.ui.credits.source", { text: row.source })}
            </dd>
            <dd className="credits__field">
              {t("loc.ui.credits.statement", { text: row.statement })}
            </dd>
          </div>
        ))}
      </dl>
    </Panel>
  );
}
