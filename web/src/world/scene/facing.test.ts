// 服务端朝向（毫度，0 为东、逆时针，世界坐标）换成屏幕方向，NPC 按出生朝向站（w01 v3）。
import { describe, expect, it } from "vitest";
import { directionRow } from "../sprites/flare-sprite";
import { facingScreenDir, npcFaceDir } from "./facing";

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

// 总指挥 2026-12-31：对话时 NPC 转向玩家（8 向就近取整，由 directionRow 取整），关掉对话后回到地图的 facing_deg。
describe("NPC 朝向", () => {
  it("没在对话：按地图朝向", () => {
    expect(directionRow(npcFaceDir({ sx: 0, sy: 0 }, 270_000, false, { sx: -100, sy: 0 }))).toBe(row(270));
  });

  it("对话中：朝向玩家所在的屏幕方向", () => {
    expect(directionRow(npcFaceDir({ sx: 0, sy: 0 }, 270_000, true, { sx: 0, sy: 100 }))).toBe(row(225));
    expect(directionRow(npcFaceDir({ sx: 0, sy: 0 }, 270_000, true, { sx: 0, sy: -100 }))).toBe(row(45));
  });

  it("对话中但不知道玩家在哪、或玩家站在 NPC 身上：按地图朝向", () => {
    expect(directionRow(npcFaceDir({ sx: 0, sy: 0 }, 180_000, true, null))).toBe(row(180));
    expect(directionRow(npcFaceDir({ sx: 0, sy: 0 }, 180_000, true, { sx: 0, sy: 0 }))).toBe(row(180));
  });
});
