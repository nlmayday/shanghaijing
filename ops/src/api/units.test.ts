import { describe, expect, it } from "vitest";
import { fromScaled, fromUnit, toScaled, toUnit, UnitError } from "./units";

describe("单位换算", () => {
  it("百分比与万分比、秒与毫秒、倍率与定点、资质与百万分", () => {
    expect(toUnit("20", "percent")).toBe("2000");
    expect(toUnit("12.5", "percent")).toBe("1250");
    expect(toUnit("1.2", "seconds")).toBe("1200");
    expect(toUnit("0.96", "seconds")).toBe("960");
    expect(toUnit("1.5", "ratio")).toBe("15000");
    expect(toUnit("1.00", "micro")).toBe("1000000");
    expect(toUnit("-3", "int")).toBe("-3");
    expect(fromUnit("2464", "percent")).toBe("24.64");
    expect(fromUnit(960, "seconds")).toBe("0.96");
    expect(fromUnit("-15000", "ratio")).toBe("-1.5");
    expect(fromUnit("0", "micro")).toBe("0");
  });

  it("往返不丢精度", () => {
    const samples = ["0", "0.01", "1", "12.34", "99.99", "100", "-7.5", "123456789.12", "0.05"];
    for (const unit of ["percent", "ratio", "seconds", "micro"] as const) {
      for (const s of samples) {
        expect(fromUnit(toUnit(s, unit), unit)).toBe(s);
      }
    }
    // 大整数不经浮点
    expect(fromScaled(toScaled("9007199254740993.1234", 4), 4)).toBe("9007199254740993.1234");
    for (let v = -2000; v <= 2000; v += 7) {
      expect(toScaled(fromScaled(v, 2), 2)).toBe(String(v));
    }
  });

  it("超出精度或不是数字时报错，不静默取整", () => {
    expect(() => toUnit("12.345", "percent")).toThrow(UnitError);
    expect(() => toUnit("1.2345", "seconds")).toThrow(UnitError);
    expect(() => toUnit("abc", "int")).toThrow(UnitError);
    expect(() => toUnit("1e3", "int")).toThrow(UnitError);
    expect(() => toUnit("", "int")).toThrow(UnitError);
    expect(toUnit("12.300", "percent")).toBe("1230");
  });
});
