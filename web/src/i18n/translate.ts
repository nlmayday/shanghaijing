// 文案取用：按键取文案并插值（04_ux/02 §11：文案用键和参数，不拼接句法）。
// 键名与配置表的本地化键同一套写法：loc.<域>.<对象>[.<字段>]（06_data/04 §3 display_name_key）。

/** 从文案模板里取出 {变量} 名。 */
export type VarsOf<S extends string> = S extends `${string}{${infer V}}${infer Rest}` ? V | VarsOf<Rest> : never;

export type VarValue = string | number | bigint;

/** 有变量的键必须传齐变量；没有变量的键不能传。 */
export type ArgsFor<S extends string> = [VarsOf<S>] extends [never] ? [] : [vars: Record<VarsOf<S>, VarValue>];

export interface CopyIssue {
  readonly kind: "missing-key" | "missing-var";
  readonly key: string;
  readonly detail: string;
}

export interface TranslatorOptions {
  /** dev：缺变量直接抛错；prod：显示键名并上报。 */
  readonly mode: "dev" | "prod";
  readonly report: (issue: CopyIssue) => void;
  readonly locale: string;
}

export interface Translator<T extends Readonly<Record<string, string>>> {
  t<K extends keyof T & string>(key: K, ...args: ArgsFor<T[K]>): string;
  /** 动态键（服务端下发、配置引用）：不存在时回退为键名并上报，从不抛异常。 */
  lookup(key: string, vars?: Readonly<Record<string, VarValue>>): string;
  has(key: string): boolean;
}

const PLACEHOLDER = /\{([a-zA-Z_][\w]*)\}/gu;

export function createTranslator<T extends Readonly<Record<string, string>>>(
  table: T,
  options: TranslatorOptions,
): Translator<T> {
  const numberFormat = new Intl.NumberFormat(options.locale);
  const reported = new Set<string>();

  const report = (issue: CopyIssue): void => {
    const id = `${issue.kind}:${issue.key}:${issue.detail}`;
    if (reported.has(id)) return;
    reported.add(id);
    options.report(issue);
  };

  const format = (key: string, template: string, vars: Readonly<Record<string, VarValue>> | undefined): string => {
    let missing: string | null = null;
    const out = template.replace(PLACEHOLDER, (whole, name: string) => {
      const value = vars?.[name];
      if (value === undefined) {
        missing ??= name;
        return whole;
      }
      return typeof value === "number" || typeof value === "bigint" ? numberFormat.format(value) : value;
    });
    if (missing === null) return out;
    if (options.mode === "dev") throw new Error(`copy ${key} is missing variable {${missing}}`);
    report({ kind: "missing-var", key, detail: missing });
    return key;
  };

  const has = (key: string): boolean => Object.prototype.hasOwnProperty.call(table, key);

  return {
    t(key, ...args) {
      return format(key, table[key] as string, args[0]);
    },
    lookup(key, vars) {
      if (!has(key)) {
        report({ kind: "missing-key", key, detail: "" });
        return key;
      }
      return format(key, table[key] as string, vars);
    },
    has,
  };
}
