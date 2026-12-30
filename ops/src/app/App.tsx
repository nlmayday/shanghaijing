// 工作台外壳：左侧页面清单，顶部覆盖提示、种子与参数覆盖面板，右侧当前页。
import { lazy, Suspense, useEffect, useState, type ReactNode } from "react";
import { callCalc } from "../api/client";
import { PAGE_TITLES, TEXT } from "../i18n/zh";
import { NO_OVERRIDES, OverrideBanner, OverridePanel, type OverrideState } from "../ui/OverridePanel";
import { CalcPage } from "./CalcPage";
import { PAGES, pageById } from "./pages";
import { RANGE_TEXT } from "../i18n/range";
import { ARENA_TEXT } from "../i18n/arena";
import { RANGE_HASH, rangeConnFromEnv, rangeWebFromEnv } from "../range/env";

// 试验场页单独分包（P1-D16），不进工作台首屏。
const RangePage = lazy(() => import("../range/RangePage").then((m) => ({ default: m.RangePage })));
// GM 测试页单独分包（P2-D09）。
const ArenaPage = lazy(() => import("../arena/ArenaPage").then((m) => ({ default: m.ArenaPage })));
const ARENA_HASH = "arena";

type Catalog = Readonly<Record<string, readonly string[]>>;

function currentPage(): string {
  return window.location.hash.replace(/^#\/?/, "") || "home";
}

async function loadCatalog(): Promise<Catalog> {
  const r = await callCalc("GetCatalog", {});
  if (r.kind !== "ok" || !Array.isArray(r.response.entries)) return {};
  const out: Record<string, string[]> = {};
  for (const e of r.response.entries) {
    if (typeof e !== "object" || e === null || Array.isArray(e)) continue;
    const kind = String(e.kind ?? "");
    (out[kind] ??= []).push(String(e.id ?? ""));
  }
  return out;
}

function CalcMain({ children }: { children: ReactNode }): ReactNode {
  return <main className="main">{children}</main>;
}

export function App(): ReactNode {
  const [pageId, setPageId] = useState(currentPage);
  const [seed, setSeed] = useState("");
  const [overrides, setOverrides] = useState<OverrideState>(NO_OVERRIDES);
  const [catalog, setCatalog] = useState<Catalog>({});
  useEffect(() => {
    const onHash = (): void => setPageId(currentPage());
    window.addEventListener("hashchange", onHash);
    void loadCatalog().then(setCatalog);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);
  const page = pageById(pageId);
  return (
    <div className="shell">
      <OverrideBanner state={overrides} />
      <nav className="nav">
        <h1>{TEXT.appTitle}</h1>
        <ul>
          {PAGES.map((p) => (
            <li key={p.id}>
              <a href={`#/${p.id}`} aria-current={pageId !== RANGE_HASH && pageId !== ARENA_HASH && p.id === page.id ? "page" : undefined}>
                {PAGE_TITLES[p.id] ?? p.id}
              </a>
            </li>
          ))}
          <li>
            <a href={`#/${RANGE_HASH}`} aria-current={pageId === RANGE_HASH ? "page" : undefined}>
              {RANGE_TEXT.navTitle}
            </a>
          </li>
          <li>
            <a href={`#/${ARENA_HASH}`} aria-current={pageId === ARENA_HASH ? "page" : undefined}>
              {ARENA_TEXT.navTitle}
            </a>
          </li>
        </ul>
      </nav>
      {pageId === RANGE_HASH ? (
        <main className="main">
          <Suspense fallback={<div className="result result-loading">{RANGE_TEXT.stateLoading}</div>}>
            <RangePage conn={rangeConnFromEnv()} webUrl={rangeWebFromEnv()} />
          </Suspense>
        </main>
      ) : pageId === ARENA_HASH ? (
        <main className="main">
          <Suspense fallback={<div className="result result-loading">{ARENA_TEXT.stateLoading}</div>}>
            <ArenaPage />
          </Suspense>
        </main>
      ) : (
        <CalcMain>
        <div className="toolbar">
          <label className="field field-inline">
            <span className="field-label">{TEXT.seed}</span>
            <input value={seed} placeholder={TEXT.seedHint} inputMode="numeric" onChange={(e) => setSeed(e.target.value)} />
          </label>
          <OverridePanel state={overrides} onChange={setOverrides} paramKeys={catalog.param ?? []} />
        </div>
        <CalcPage key={page.id} page={page} seed={seed} overrides={overrides} catalog={catalog} />
        </CalcMain>
      )}
    </div>
  );
}
