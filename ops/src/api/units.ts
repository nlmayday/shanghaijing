// 单位换算：界面上的十进制文本与协议里的整数单位互转（proto/shj/v1/README.md“数值与单位”）。
// 全程用字符串与 BigInt，不经过浮点，往返不丢精度。

/** 每种单位相对协议整数的小数位数：百分比→万分比 2 位，倍率→_fp 4 位，秒→毫秒 3 位，→_micro 6 位。 */
export const UNIT_DIGITS = {
  int: 0,
  percent: 2,
  ratio: 4,
  seconds: 3,
  micro: 6,
} as const;

export type Unit = keyof typeof UNIT_DIGITS;

export class UnitError extends Error {}

const DECIMAL = /^([+-]?)(\d+)(?:\.(\d+))?$/;

/** 把十进制文本按 digits 位放大成整数文本；小数位超过 digits 时报错（不静默取整）。 */
export function toScaled(text: string, digits: number): string {
  const m = DECIMAL.exec(text.trim());
  if (!m) throw new UnitError(text);
  const [, sign = "", whole = "", frac = ""] = m;
  const trimmed = frac.replace(/0+$/, "");
  if (trimmed.length > digits) throw new UnitError(text);
  const scaled = BigInt(whole + trimmed.padEnd(digits, "0"));
  return (sign === "-" && scaled !== 0n ? -scaled : scaled).toString();
}

/** toScaled 的逆运算：整数文本缩小 digits 位，去掉多余的零。 */
export function fromScaled(value: string | number | bigint, digits: number): string {
  let n = BigInt(value);
  const neg = n < 0n;
  if (neg) n = -n;
  const s = n.toString().padStart(digits + 1, "0");
  const whole = s.slice(0, s.length - digits);
  const frac = s.slice(s.length - digits).replace(/0+$/, "");
  return (neg ? "-" : "") + whole + (frac ? "." + frac : "");
}

export function toUnit(text: string, unit: Unit): string {
  return toScaled(text, UNIT_DIGITS[unit]);
}

export function fromUnit(value: string | number | bigint, unit: Unit): string {
  return fromScaled(value, UNIT_DIGITS[unit]);
}
