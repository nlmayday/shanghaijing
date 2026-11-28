// 计算页表单：按字段规格画输入框；选项来自 GetCatalog 或协议枚举。
import type { ReactNode } from "react";
import type { FieldSpec, FormValues } from "../api/forms";
import { fieldLabel } from "../i18n/zh";

export interface CalcFormProps {
  readonly fields: readonly FieldSpec[];
  readonly values: FormValues;
  readonly options: (field: FieldSpec) => readonly string[];
  readonly onChange: (path: string, value: string) => void;
}

function Input({ field, value, options, onChange }: { field: FieldSpec; value: string; options: readonly string[]; onChange: (v: string) => void }): ReactNode {
  const id = `f-${field.path}`;
  if (field.kind === "bool") {
    return <input id={id} type="checkbox" checked={value === "true"} onChange={(e) => onChange(e.target.checked ? "true" : "")} />;
  }
  if (field.kind === "enum" && options.length > 0) {
    return (
      <select id={id} value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="" />
        {options.map((o) => (
          <option key={o} value={o}>
            {o}
          </option>
        ))}
      </select>
    );
  }
  return <input id={id} type="text" inputMode={field.kind === "text" || field.kind === "enum" ? "text" : "decimal"} value={value} onChange={(e) => onChange(e.target.value)} />;
}

export function CalcForm({ fields, values, options, onChange }: CalcFormProps): ReactNode {
  return (
    <div className="calc-form">
      {fields.map((f) => (
        <label key={f.path} className="field" htmlFor={`f-${f.path}`}>
          <span className="field-label">{fieldLabel(f.path)}</span>
          <Input field={f} value={values[f.path] ?? ""} options={options(f)} onChange={(v) => onChange(f.path, v)} />
        </label>
      ))}
    </div>
  );
}
