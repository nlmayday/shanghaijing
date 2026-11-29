import { afterEach, describe, expect, it, vi } from "vitest";
import { isResourceId } from "../../../assets/manifest";
import { setCopyReporter } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { HUD_ICONS, manualIconId, realmNodeLabel, sameHudView, statusIconId, targetDisplayName } from "./hud-model";
import { EMPTY_HUD_VIEW, type HudView } from "./hud-types";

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
    target: { id: "7", kind: "monster", name: "", templateId: "m101", hp: 5, hpMax: 9, shield: 0, distanceM: 3.2, statuses: [{ statusId: "flaw", stacks: 1 }] },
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
