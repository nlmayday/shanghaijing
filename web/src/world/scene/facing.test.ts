// 服务端朝向（毫度，0 为东、逆时针，世界坐标）换成屏幕方向，NPC 按出生朝向站（w01 v3）。
import { describe, expect, it } from "vitest";
import { directionRow } from "../sprites/flare-sprite";
import { facingScreenDir } from "./facing";

const row = (deg: number): number => directionRow(facingScreenDir(deg * 1000));

describe("朝向到屏幕方向", () => {
  it("按 worldToScreen 的投影：世界东（0°）朝屏幕右上，北（90°）朝左上，西朝左下，南朝右下", () => {
    expect(row(0)).toBe(3);
    expect(row(90)).toBe(1);
    expect(row(180)).toBe(7);
    expect(row(270)).toBe(5);
  });

  it("东北（45°）朝屏幕正上（背对镜头），西南（225°）朝屏幕正下（面向镜头）", () => {
    expect(row(45)).toBe(2);
    expect(row(225)).toBe(6);
  });
});
