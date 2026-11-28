// 一个计算页：表单 → 请求 → 结果区；页头显示配置哈希、公式版本、种子。
import { useCallback, useEffect, useState, type ReactNode } from "react";
import { callCalc, type ResultState } from "../api/client";
import { encodeForm, FormError, type FieldSpec, type FormValues } from "../api/forms";
import { PAGE_TITLES, TEXT, fieldLabel } from "../i18n/zh";
import { CalcForm } from "../ui/CalcForm";
import { MatrixView } from "../ui/MatrixView";
import { MetaBar } from "../ui/MetaBar";
import { activeOverrides, type OverrideState } from "../ui/OverridePanel";
import { ResultArea } from "../ui/ResultArea";
import { StatusView } from "../ui/StatusView";
import type { PageSpec } from "./pages";

export interface CalcPageProps {
  readonly page: PageSpec;
  readonly seed: string;
  readonly overrides: OverrideState;
  readonly catalog: Readonly<Record<string, readonly string[]>>;
}

export function CalcPage({ page, seed, overrides, catalog }: CalcPageProps): ReactNode {
  const [values, setValues] = useState<FormValues>({});
  const [state, setState] = useState<ResultState>({ kind: "empty" });
  const run = useCallback(async () => {
    let request;
    try {
      request = encodeForm(page, values, { seed, overrides: activeOverrides(overrides) });
    } catch (e) {
      const detail = e instanceof FormError ? `${fieldLabel(e.path)}: ${e.input}` : String(e);
      setState({ kind: "error", code: TEXT.formError, detail });
      return;
    }
    setState({ kind: "loading" });
    setState(await callCalc(page.method, request, { onProgress: (p) => setState({ kind: "loading", progressBps: p }) }));
  }, [page, values, seed, overrides]);

  useEffect(() => {
    if (page.fields.length === 0) void run(); // 首页与待核项没有输入，进页即查询
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page.id]);

  const options = (f: FieldSpec): readonly string[] => {
    const kind = page.catalog?.[f.path];
    return (kind ? catalog[kind] : undefined) ?? f.options ?? [];
  };
  const ok = state.kind === "ok" ? state : undefined;
  return (
    <article className="calc-page" data-page={page.id}>
      <header className="page-head">
        <h2>{PAGE_TITLES[page.id] ?? page.id}</h2>
        <MetaBar request={ok?.request} response={ok?.response} />
      </header>
      {page.noteKey && (
        <p className="page-note" data-testid="page-note">
          {TEXT[page.noteKey]}
        </p>
      )}
      <div className="page-body">
        {page.fields.length > 0 && (
          <form
            className="page-form"
            onSubmit={(e) => {
              e.preventDefault();
              void run();
            }}
          >
            <CalcForm fields={page.fields} values={values} options={options} onChange={(p, v) => setValues((cur) => ({ ...cur, [p]: v }))} />
            <button type="submit" className="btn btn-primary" disabled={state.kind === "loading"}>
              {TEXT.submit}
            </button>
          </form>
        )}
        <section className="page-result" aria-label={TEXT.output}>
          {page.id === "home" && ok ? (
            <StatusView response={ok.response} />
          ) : (
            <ResultArea state={state}>{page.id === "matrix" && ok ? <MatrixView response={ok.response} /> : null}</ResultArea>
          )}
        </section>
      </div>
    </article>
  );
}
