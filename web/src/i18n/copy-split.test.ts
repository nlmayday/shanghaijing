import { describe, expect, it } from "vitest";
import { ErrorCode } from "../protocol/enums";
import { errorCopyKey } from "./errors";
import { hasCopy, lookupCopy, registerCopy, t } from "./index";
import { FIRST_SCREEN_PREFIXES, isFirstScreenKey } from "./locales/first-screen";
import { zhCN } from "./locales/zh-CN";
import { zhCNGallery } from "./locales/zh-CN-gallery";
import { zhCNWorld } from "./locales/zh-CN-world";
import { zhCNWorldLate } from "./locales/zh-CN-world-late";
import { lateCopyReady } from "./world-copy";

// 首屏文案表拆分（总指挥 2026-12-25）：首屏只留登录、选角、建角、通用错误码要用的文案；
// 进游戏以后用的在世界文案表，样张页用的在样张文案表，各随自己的分包加载后登记进同一个 t()。
describe("首屏文案表只含白名单前缀", () => {
  it("主文案表里每个键都在首屏白名单里", () => {
    const outside = Object.keys(zhCN).filter((k) => !isFirstScreenKey(k));
    expect(outside).toEqual([]);
  });

  it("游戏内的错误码、技能、境界、样张不在白名单里", () => {
    for (const key of ["loc.err.skill_on_cooldown", "loc.err.shop_limit_reached", "loc.skill.qmj_a1.name", "loc.manual.qmj_sha.name", "loc.ui.gallery.title", "loc.ui.compare.title"]) {
      expect(isFirstScreenKey(key), key).toBe(false);
    }
  });

  it("登录、选角与通用错误码在白名单里", () => {
    for (const key of ["loc.ui.login.title", "loc.ui.role.title", "loc.class.qmj.name", "loc.err.unknown", "loc.err.auth_ticket_expired", "loc.err.character_slots_full", "loc.err.timeout"]) {
      expect(isFirstScreenKey(key), key).toBe(true);
    }
    expect(FIRST_SCREEN_PREFIXES.length).toBeGreaterThan(0);
  });
});

describe("世界与样张文案表", () => {
  it("和主文案表、彼此之间没有重复的键", () => {
    const main = new Set(Object.keys(zhCN));
    const world = Object.keys(zhCNWorld);
    expect(world.filter((k) => main.has(k))).toEqual([]);
    expect(Object.keys(zhCNGallery).filter((k) => main.has(k) || Object.prototype.hasOwnProperty.call(zhCNWorld, k))).toEqual([]);
  });

  it("世界文案表里没有首屏白名单的键（那些留在主表）", () => {
    expect(Object.keys(zhCNWorld).filter(isFirstScreenKey)).toEqual([]);
  });

  it("登记后 t、hasCopy、lookupCopy 都查得到；错误码文案键也认登记进来的表", () => {
    registerCopy({ "loc.test.split.only": "拆分测试" });
    expect(hasCopy("loc.test.split.only")).toBe(true);
    expect(lookupCopy("loc.test.split.only")).toBe("拆分测试");
    expect(t("loc.err.skill_on_cooldown")).toBe(zhCNWorldLate["loc.err.skill_on_cooldown"]);
    expect(errorCopyKey(ErrorCode.SKILL_ON_COOLDOWN)).toBe("loc.err.skill_on_cooldown");
  });
});

// 世界分包预算（总指挥 2026-12-25）：游戏内错误码、技能说明等长文案再拆一层，进世界后、会话开始前异步加载。
describe("世界后加载文案表", () => {
  it("不和其他表重复，也不含首屏白名单的键", () => {
    const others = new Set([...Object.keys(zhCN), ...Object.keys(zhCNWorld), ...Object.keys(zhCNGallery)]);
    expect(Object.keys(zhCNWorldLate).filter((k) => others.has(k))).toEqual([]);
    expect(Object.keys(zhCNWorldLate).filter(isFirstScreenKey)).toEqual([]);
  });

  it("游戏内错误码与技能说明在后加载表里；进世界失败的提示留在世界表里（加载前就可能要显示）", () => {
    expect(Object.prototype.hasOwnProperty.call(zhCNWorldLate, "loc.err.skill_on_cooldown")).toBe(true);
    expect(Object.keys(zhCNWorldLate).some((k) => k.startsWith("loc.skill."))).toBe(true);
    expect(Object.keys(zhCNWorld).some((k) => k.startsWith("loc.ui.world."))).toBe(true);
    expect(Object.keys(zhCNWorldLate).some((k) => k.startsWith("loc.ui.world."))).toBe(false);
  });

  it("lateCopyReady 加载并登记后加载表；重复调用是同一个 Promise", async () => {
    expect(lateCopyReady()).toBe(lateCopyReady());
    await lateCopyReady();
    expect(hasCopy("loc.err.skill_on_cooldown")).toBe(true);
  });

  it("还没登记的键：t 不抛错，退回键名（与 lookupCopy 一样上报）", () => {
    const untyped = t as unknown as (key: string) => string;
    expect(untyped("loc.test.never_registered")).toBe("loc.test.never_registered");
  });
});
