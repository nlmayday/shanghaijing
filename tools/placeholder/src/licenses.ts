/**
 * ASSET_LICENSES.csv: one row per licensed source (AGENTS.md §8; ART-AT-012).
 * Columns are fixed by the header; resource_id is the reference a manifest
 * entry's `license` field points at.
 */
export interface LicenseRow {
  readonly resource_id: string;
  readonly generation_tool_model: string;
  readonly manual_modification: string;
  readonly date: string;
  readonly originality_statement: string;
}

export const LICENSE_COLUMNS = ["resource_id", "generation_tool_model", "manual_modification", "date", "originality_statement"] as const;

/** Parses RFC 4180 CSV (quoted fields, doubled quotes) and checks the header. */
export function parseLicenses(text: string): Map<string, LicenseRow> {
  const rows = parseCsv(text.replace(/^﻿/, ""));
  const header = rows.shift();
  if (!header || header.join(",") !== LICENSE_COLUMNS.join(",")) {
    throw new Error(`ASSET_LICENSES.csv 表头应为 ${LICENSE_COLUMNS.join(",")}`);
  }
  const out = new Map<string, LicenseRow>();
  for (const cells of rows) {
    if (cells.length === 1 && cells[0] === "") continue;
    if (cells.length !== LICENSE_COLUMNS.length) {
      throw new Error(`ASSET_LICENSES.csv 行 ${cells[0] ?? "?"} 有 ${cells.length} 列，应为 ${LICENSE_COLUMNS.length}`);
    }
    const [resource_id, generation_tool_model, manual_modification, date, originality_statement] = cells as [string, string, string, string, string];
    out.set(resource_id, { resource_id, generation_tool_model, manual_modification, date, originality_statement });
  }
  return out;
}

function parseCsv(text: string): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = "";
  let quoted = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i]!;
    if (quoted) {
      if (ch === '"' && text[i + 1] === '"') {
        cell += '"';
        i++;
      } else if (ch === '"') quoted = false;
      else cell += ch;
    } else if (ch === '"') quoted = true;
    else if (ch === ",") {
      row.push(cell);
      cell = "";
    } else if (ch === "\n" || ch === "\r") {
      if (ch === "\r" && text[i + 1] === "\n") i++;
      row.push(cell);
      rows.push(row);
      row = [];
      cell = "";
    } else cell += ch;
  }
  if (cell !== "" || row.length > 0) {
    row.push(cell);
    rows.push(row);
  }
  return rows;
}
