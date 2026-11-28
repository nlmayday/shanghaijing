// 首页：配置版本与校验状态（试玩清单第 1 步）。尚无数据的域显示“该域尚无数据”。
import type { JsonObject, JsonValue } from "@bufbuild/protobuf";
import type { ReactNode } from "react";
import { CHECK_STATES, TEXT } from "../i18n/zh";

function list(v: JsonValue | undefined): JsonObject[] {
  return Array.isArray(v) ? (v.filter((e) => typeof e === "object" && e !== null && !Array.isArray(e)) as JsonObject[]) : [];
}

export function StatusView({ response }: { response: JsonObject }): ReactNode {
  const checks = list(response.checks);
  const domains = list(response.domains);
  const loaded = typeof response.loadedAtUnixMs === "string" ? new Date(Number(response.loadedAtUnixMs)).toISOString() : "—";
  return (
    <div className="status-view">
      <p>
        {TEXT.loadedAt} <code>{loaded}</code>
      </p>
      <h3>{TEXT.checks}</h3>
      <div className="table-wrap">
        <table className="result-table">
          <tbody>
            {checks.map((c) => {
              const state = String(c.state ?? "");
              return (
                <tr key={String(c.checkId)} data-check-state={state}>
                  <td>
                    <code>{String(c.checkId)}</code>
                  </td>
                  <td className={`check-${state.toLowerCase()}`}>{CHECK_STATES[state] ?? state}</td>
                  <td>{typeof c.detail === "string" ? c.detail : ""}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <h3>{TEXT.domains}</h3>
      <div className="table-wrap">
        <table className="result-table">
          <tbody>
            {domains.map((d) => (
              <tr key={String(d.domainId)}>
                <td>
                  <code>{String(d.domainId)}</code>
                </td>
                <td>{d.hasData ? `${TEXT.tableCount} ${String(d.tableCount ?? 0)} · ${TEXT.drafts} ${String(d.draftObjectCount ?? 0)}` : TEXT.noData}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
