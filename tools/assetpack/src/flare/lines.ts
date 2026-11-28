/** One meaningful line of a Flare definition file. */
export interface DefLine {
  /** 1-based line number in the file, for error messages. */
  readonly number: number;
  readonly text: string;
}

/** Returns the non-empty, non-comment lines of a definition file. */
export function meaningfulLines(source: string): DefLine[] {
  return source
    .split(/\r?\n/)
    .map((raw, index) => ({ number: index + 1, text: raw.trim() }))
    .filter((line) => line.text !== "" && !line.text.startsWith("#"));
}

/** Builds an error that points at a file and line. */
export function defError(file: string, line: DefLine, message: string): Error {
  return new Error(`${file}:${line.number}: ${message} (${line.text.slice(0, 80)})`);
}

/**
 * Parses a comma-separated list of whole numbers, e.g. the right-hand side
 * of `frame=0,1,10,20,30,40,5,6`. Returns null when any part is not an integer.
 */
export function parseIntegers(text: string): number[] | null {
  const parts = text.split(",").map((part) => part.trim());
  const numbers = parts.map((part) => (/^-?\d+$/.test(part) ? Number(part) : Number.NaN));
  return numbers.some((n) => Number.isNaN(n)) ? null : numbers;
}

/** Splits `key=value`; returns null for lines without an equals sign. */
export function keyValue(text: string): readonly [string, string] | null {
  const at = text.indexOf("=");
  return at < 0 ? null : [text.slice(0, at).trim(), text.slice(at + 1).trim()];
}
