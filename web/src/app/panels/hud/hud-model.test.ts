import { afterEach, describe, expect, it, vi } from "vitest";
import { isResourceId } from "../../../assets/manifest";
import { setCopyReporter } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { HUD_ICONS, manualIconId, realmNodeLabel, respawnButtonOf, respawnPointText, sameHudView, skillLockReason, statusIconId, targetDisplayName } from "./hud-model";
import { EMPTY_HUD_VIEW, type HudDeath, type HudView } from "./hud-types";

describe("图标资源 ID", () => {
  it("状态与功法图标：SKL_<ID 去下划线大写>_DEFAULT_ICON_V001", () => {
    expect(statusIconId("sword_qi")).toBe("SKL_SWORDQI_DEFAULT_ICON_V001");
    expect(statusIconId("super_armor")).toBe("SKL_SUPERARMOR_DEFAULT_ICON_V001");
    expect(statusIconId("shield")).toBe("SKL_SHIELD_DEFAULT_ICON_V001");
    expect(statusIconId("flaw")).toBe("SKL_FLAW_DEFAULT_ICON_V001");
    expect(manualIconId("qmj_sha")).toBe("SKL_QMJSHA_DEFAULT_ICON_V001");
  });

  it("三张位图图标都是合法资源 ID", () => {
    for (const id of Object.values(HUD_ICONS)) expect(isResourceId(id)).toBe(true);
    expect(HUD_ICONS.safeZone).toBe("UI_SAFEZONE_DEFAULT_ICON_V001");
    expect(HUD_ICONS.death).toBe("UI_DEATH_DEFAULT_ICON_V001");
    expect(HUD_ICONS.respawn).toBe("UI_RESPAWN_DEFAULT_ICON_V001");
  });

  it("写法不合规的状态 ID 退回通用占位而不抛异常", () => {
    expect(() => statusIconId("")).not.toThrow();
    expect(isResourceId(statusIconId("奇怪 id"))).toBe(true);
  });
});

describe("境界节点名", () => {
  it("按节点号取文案表", () => {
    expect(realmNodeLabel(1)).toBe("炼气初期");
    expect(realmNodeLabel(12)).toBe("金丹圆满");
    // 节点 0（快照未到或模拟源）没有文案：留空，不显示键名原文。
    expect(realmNodeLabel(0)).toBe("");
  });
});

describe("目标名称", () => {
  afterEach(() => setCopyReporter((i) => console.warn(i.key)));

  it("玩家用服务端名字；怪物按模板取文案表；木桩用木桩文案", () => {
    expect(targetDisplayName({ kind: "player", name: "青锋", templateId: "" })).toBe("青锋");
    expect(targetDisplayName({ kind: "monster", name: "", templateId: "m101" })).toBe("青丘狐灵");
    expect(targetDisplayName({ kind: "monster", name: "", templateId: "m103" })).toBe("黑水幼蛇");
    expect(targetDisplayName({ kind: "dummy", name: "", templateId: "" })).toBe(th("loc.monster.dummy.name"));
  });

  it("异种词缀（P2-C24）：词缀名·怪物名；词缀名没有文案时只显示怪物名", () => {
    expect(targetDisplayName({ kind: "monster", name: "", templateId: "m106", affixNameKey: "loc.monster.affix.rift.name" })).toBe(`${th("loc.monster.affix.rift.name")}·${th("loc.monster.m106.name")}`);
    expect(targetDisplayName({ kind: "monster", name: "", templateId: "m101", affixNameKey: "" })).toBe("青丘狐灵");
  });

  it("怪物没有文案时回退显示模板 ID，并且只上报一次", () => {
    const report = vi.fn();
    setCopyReporter(report);
    const target = { kind: "monster", name: "", templateId: "m999" } as const;
    expect(targetDisplayName(target)).toBe("m999");
    expect(targetDisplayName(target)).toBe("m999");
    expect(report).toHaveBeenCalledTimes(1);
  });
});

describe("视图比较（避免无变化时重渲染）", () => {
  const base: HudView = {
    ...EMPTY_HUD_VIEW,
    phase: "ready",
    dots: [{ x: 1, y: 2, kind: "monster" }],
    target: { id: "7", kind: "monster", name: "", templateId: "m101", artId: "MON_M101_DEFAULT_ART_V001", classId: "", hp: 5, hpMax: 9, shield: 0, distanceM: 3.2, statuses: [{ statusId: "flaw", stacks: 1 }], rank: null, returning: false },
  };
  const copy = (): HudView => JSON.parse(JSON.stringify(base)) as HudView;

  it("内容相同返回 true，哪怕是不同的对象", () => {
    expect(sameHudView(base, copy())).toBe(true);
    expect(sameHudView(EMPTY_HUD_VIEW, EMPTY_HUD_VIEW)).toBe(true);
  });

  it("任一字段不同返回 false", () => {
    const moved = copy();
    expect(sameHudView(base, { ...moved, dots: [{ x: 1, y: 3, kind: "monster" }] })).toBe(false);
    expect(sameHudView(base, { ...moved, net: "weak" })).toBe(false);
    expect(sameHudView(base, { ...moved, target: null })).toBe(false);
    expect(sameHudView(base, { ...moved, dots: [] })).toBe(false);
    const hit = moved.target === null ? null : { ...moved.target, hp: 4 };
    expect(sameHudView(base, { ...moved, target: hit })).toBe(false);
  });
});

describe("复活按钮状态（P1-C12）", () => {
  const READY_DEATH: HudDeath = { remainingSec: 0, canRespawn: true, pending: false, failure: null, pointNameKey: "", killer: null };

  it("可用：服务端放行、网络正常、没有进行中的请求", () => {
    expect(respawnButtonOf(READY_DEATH, "ok")).toEqual({ state: "idle" });
    expect(respawnButtonOf(READY_DEATH, "weak")).toEqual({ state: "idle" });
  });

  it("等待：请求已发出，等服务端结果", () => {
    expect(respawnButtonOf({ ...READY_DEATH, pending: true }, "ok")).toEqual({ state: "pending" });
  });

  it("错误：带上服务端拒绝的原因，可以再点", () => {
    expect(respawnButtonOf({ ...READY_DEATH, failure: "还不能复活" }, "ok")).toEqual({ state: "error", errorText: "还不能复活" });
  });

  it("禁用（倒计时）：说明还要几秒；服务端没放行也要说明", () => {
    expect(respawnButtonOf({ ...READY_DEATH, remainingSec: 3, canRespawn: false }, "ok")).toEqual({
      state: "disabled",
      disabledReason: th("loc.ui.hud.death.countdown", { seconds: 3 }),
    });
    expect(respawnButtonOf({ ...READY_DEATH, canRespawn: false }, "ok")).toEqual({
      state: "disabled",
      disabledReason: th("loc.ui.hud.death.not_ready"),
    });
  });

  it("禁用（网络）：重连中或已断开时不能复活，优先于其他状态", () => {
    const reason = { state: "disabled", disabledReason: th("loc.ui.hud.death.offline") };
    expect(respawnButtonOf(READY_DEATH, "reconnecting")).toEqual(reason);
    expect(respawnButtonOf({ ...READY_DEATH, pending: true }, "down")).toEqual(reason);
  });
});

describe("技能键的网络禁用（P1-C12，供 P1-C10 的技能区使用）", () => {
  it("重连中、已断开：禁用并给出原因", () => {
    expect(skillLockReason("reconnecting")).toBe(th("loc.ui.hud.skill.net_locked"));
    expect(skillLockReason("down")).toBe(th("loc.ui.hud.skill.net_locked"));
  });
  it("正常与弱网：不禁用", () => {
    expect(skillLockReason("ok")).toBeUndefined();
    expect(skillLockReason("weak")).toBeUndefined();
  });
});

describe("复活点名称取文案（实机 2026-12-25：服务端下发了 loc.world.respawn.respawn_cy，界面却写“就近复活点”）", () => {
  it("复活点名称键在主文案表里（loc.world.respawn.*）也能取到", () => {
    expect(respawnPointText("loc.world.respawn.respawn_cy")).toBe(th("loc.ui.hud.death.point_named", { name: "赤炎关" }));
  });
  it("空键写通用的“就近复活点”", () => {
    expect(respawnPointText("")).toBe(th("loc.ui.hud.death.point"));
  });
});
