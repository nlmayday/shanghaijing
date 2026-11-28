// 版权信息页的数据：tools/placeholder 由 ASSET_LICENSES.csv 生成的 packs/licenses.json（只含用到的行）。

export interface LicenseRow {
  readonly resourceId: string;
  readonly source: string;
  readonly modification: string;
  readonly date: string;
  readonly statement: string;
}

const FIELDS = ["resource_id", "generation_tool_model", "manual_modification", "date", "originality_statement"] as const;

function parseRow(raw: unknown, i: number): LicenseRow {
  if (typeof raw !== "object" || raw === null) throw new Error(`license row ${i} is not an object`);
  const r = raw as Record<string, unknown>;
  for (const f of FIELDS) {
    if (typeof r[f] !== "string") throw new Error(`license row ${i} missing ${f}`);
  }
  return {
    resourceId: r["resource_id"] as string,
    source: r["generation_tool_model"] as string,
    modification: r["manual_modification"] as string,
    date: r["date"] as string,
    statement: r["originality_statement"] as string,
  };
}

const isExternal = (row: LicenseRow): boolean => row.source.startsWith("External");

export function parseLicenses(raw: unknown): readonly LicenseRow[] {
  if (!Array.isArray(raw)) throw new Error("licenses is not an array");
  return raw
    .map(parseRow)
    .sort((a, b) => Number(isExternal(b)) - Number(isExternal(a)) || a.resourceId.localeCompare(b.resourceId));
}
