// @vitest-environment jsdom
// 接到资产会话的境界窗口（P2-C06，B09）：境界页取世界状态的修为与节点；突破走资产命令，被拒写服务端错误码对应的文案。
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { create } from "@bufbuild/protobuf";
import { AssetResult, LoadoutViolation } from "../../../gen/shj/v1/asset_pb";
import { SkillDisplaySchema } from "../../../gen/shj/v1/world_combat_pb";
import { ManualDisplaySchema } from "../../../gen/shj/v1/world_pb";
import type { ArtsSource } from "./arts-assets";
import { loadoutViolationText } from "./arts-violation";
import { AssetOperation } from "../../../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { tr } from "../../../i18n/realm-panel";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { createAssetSession } from "../../../state/asset";
import { createFakeAssetNet } from "../../../state/asset/testing/fake-net";
import { result, resultPayload, sync, syncPayload } from "../../../state/asset/testing/fixtures";
import { createBufferedTelemetry, type UiTelemetry } from "../../../telemetry/ui-events";
import type { AttrRow } from "../character/character-model";
import { ConnectedRealmWindow, type RealmLive } from "./ConnectedRealmWindow";

afterEach(cleanup);

const LIVE: RealmLive = {
  realmNode: 4,
  cultivation: { current: 1000, required: 1000, breakthroughReady: true, nodeNameKey: "", breakthroughEnabled: true, nextUnlockIds: ["qmj_a3"], full: true, nextNode: 5 },
  inCombat: false,
  inSafeZone: true,
  lastNodeUp: null,
  arts: null,
};

function setup(live: RealmLive = LIVE, telemetry?: UiTelemetry, attrs: readonly AttrRow[] = []) {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("a"), clientBuild: "test" });
  session.start();
  act(() => net.deliver(syncPayload(sync({ full: true, configHash: "cfg-1" })), net.sentOf("assetViewRequest")[0]?.requestId));
  const view = render(<ConnectedRealmWindow session={session} live={live} attrs={attrs} skillName={(id) => `技:${id}`} attrLabel={(id) => id} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} telemetry={telemetry} />);
  return { net, view, session };
}

/** 境界页：窗口默认停在功法页（巡检 2026-12-29），先点“境界”页签。 */
const toRealm = (): void => {
  fireEvent.click(screen.getByRole("tab", { name: tr("loc.ui.realm.tab.realm") }));
};

describe("ConnectedRealmWindow", () => {
  // 巡检 2026-12-29（总指挥裁定 10）：K 打开默认在功法页，境界仍是同一窗口的页签。
  it("打开时默认在功法页；境界是同一窗口的另一个页签", () => {
    setup();
    expect(screen.getByRole("tab", { name: tr("loc.ui.realm.tab.arts") }).getAttribute("aria-selected")).toBe("true");
    toRealm();
    expect(screen.getByTestId("realm-current")).toBeTruthy();
  });

  it("境界页：当前节点、下一节点解锁（技能名）、突破入口是正式按钮（不标临时入口，总指挥 2026-12-16）", () => {
    setup();
    toRealm();
    expect(screen.getByTestId("realm-next").textContent).toContain("技:qmj_a3");
    expect(within(screen.getByTestId("realm-breakthrough")).getByRole("button", { name: tr("loc.ui.realm.breakthrough") })).toBeTruthy();
  });

  it("没有修为状态时加载中", () => {
    setup({ ...LIVE, cultivation: null });
    expect(screen.queryByTestId("realm-current")).toBeNull();
  });

  it("按突破发 REALM_BREAKTHROUGH，目标为下一节点；被拒时在入口写错误码文案", () => {
    const { net } = setup();
    toRealm();
    fireEvent.click(within(screen.getByTestId("realm-breakthrough")).getByRole("button"));
    const sent = net.sentOf("assetCommand")[0];
    expect(sent?.payload.value).toMatchObject({ operation: AssetOperation.REALM_BREAKTHROUGH, body: { case: "realmBreakthrough", value: { targetNode: 5 } } });
    act(() => net.deliver(resultPayload(result(sent!.requestId, AssetResult.REJECTED, { operation: AssetOperation.REALM_BREAKTHROUGH, errorCode: ErrorCode.REALM_CULTIVATION_INSUFFICIENT })), sent!.requestId));
    expect(screen.getByTestId("realm-breakthrough").textContent).toContain(lookupCopy(errorCopyKey(ErrorCode.REALM_CULTIVATION_INSUFFICIENT)));
    expect(errorCopyKey(ErrorCode.REALM_CULTIVATION_INSUFFICIENT)).toBe("loc.err.realm_cultivation_insufficient");
  });

  // P2-C16 实跑（2026-12-31）：窗口在提升后才打开，提示里一条属性变化都没有；面板晚于提升到达也不会重算。
  it("节点提升：提升后才打开窗口，也按提升前的面板列出属性变化；面板后到时跟着更新", () => {
    const hp = (effective: number): AttrRow => ({ id: "hp_max", effective, cap: null, overflow: 0 }) as AttrRow;
    const up = { fromNode: 1, toNode: 2, unlockIds: [], nameKey: "", tick: 9, statsBefore: new Map() };
    const live = { ...LIVE, realmNode: 2, lastNodeUp: up, nodeUpAttrsBefore: [hp(1200)] };
    const { view, session } = setup(live, undefined, [hp(1200)]);
    toRealm();
    expect(screen.getByTestId("realm-node-up").querySelectorAll(".realm__attr")).toHaveLength(0);
    view.rerender(<ConnectedRealmWindow session={session} live={live} attrs={[hp(1427)]} skillName={(id) => `技:${id}`} attrLabel={(id) => id} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} />);
    expect(screen.getByTestId("realm-node-up").textContent).toContain("1427");
    expect(screen.getByTestId("realm-node-up").querySelectorAll(".realm__attr")).toHaveLength(1);
  });

  it("节点提升：显示提升提示（解锁技能名），可关闭", () => {
    setup({ ...LIVE, realmNode: 5, lastNodeUp: { fromNode: 4, toNode: 5, unlockIds: ["qmj_a3"], nameKey: "", tick: 9, statsBefore: new Map() } });
    toRealm();
    expect(screen.getByTestId("realm-node-up").textContent).toContain("技:qmj_a3");
    fireEvent.click(within(screen.getByTestId("realm-node-up")).getByRole("button"));
    expect(screen.queryByTestId("realm-node-up")).toBeNull();
  });
});

// P2-A09、P2-A09b：功法页取世界状态的功法与技能栏；切换走 MANUAL_SWITCH，保存装配走 SKILL_LOADOUT_SET；被拒写服务端原因。
describe("ConnectedRealmWindow 功法页", () => {
  const skill = (skillId: string, manualId: string) => create(SkillDisplaySchema, { skillId, nameKey: "", manualId, unlockNode: 1 });
  const ARTS: ArtsSource = {
    manualId: "qmj_sha",
    realmNode: 4,
    manuals: [create(ManualDisplaySchema, { manualId: "qmj_sha", nameKey: "loc.manual.qmj_sha.name" }), create(ManualDisplaySchema, { manualId: "qmj_qing", nameKey: "loc.manual.qmj_qing.name" })],
    slotUnlockNodes: [1, 1],
    equippedSkillIds: ["qmj_s1", ""],
    basicAttackSkillId: "qmj_a0",
    unlockedSkillIds: ["qmj_s1", "qmj_q2"],
    skills: new Map([skill("qmj_s1", "qmj_sha"), skill("qmj_q2", "qmj_qing")].map((d) => [d.skillId, d])),
    cooldowns: new Map(),
    manualSwitch: { readyAtUnixMs: 0, nextCost: 0, nextFree: true, currencyId: "spirit_stone", unlockNode: 3 },
  };
  const openArts = (telemetry?: UiTelemetry, arts: ArtsSource = ARTS) => {
    return setup({ ...LIVE, arts }, telemetry);
  };

  it("功法列表来自服务端，当前功法标生效中", () => {
    openArts();
    expect(screen.getAllByTestId("art-manual")).toHaveLength(2);
    expect(screen.getAllByTestId("art-manual")[0]?.dataset["active"]).toBe("true");
  });

  it("确认切换发 MANUAL_SWITCH（功法 ID）；被拒时写错误码文案", () => {
    const { net } = openArts();
    fireEvent.click(screen.getByRole("button", { name: tr("loc.ui.art.switch") }));
    fireEvent.click(screen.getByRole("button", { name: tr("loc.ui.art.confirm.ok") }));
    const sent = net.sentOf("assetCommand")[0];
    expect(sent?.payload.value).toMatchObject({ operation: AssetOperation.MANUAL_SWITCH, body: { case: "manualSwitch", value: { manualId: "qmj_qing" } } });
    act(() => net.deliver(resultPayload(result(sent!.requestId, AssetResult.REJECTED, { operation: AssetOperation.MANUAL_SWITCH, errorCode: ErrorCode.REALM_MANUAL_SWITCH_COOLDOWN })), sent!.requestId));
    expect(screen.getByTestId("art-switch-error").textContent).toBe(lookupCopy(errorCopyKey(ErrorCode.REALM_MANUAL_SWITCH_COOLDOWN)));
  });

  it("保存发 SKILL_LOADOUT_SET（空槽为空串）；违规被拒写明是哪条规则，改草稿后说明消失", () => {
    const { net } = openArts();
    fireEvent.click(screen.getByRole("button", { name: tr("loc.ui.art.submit") }));
    const sent = net.sentOf("assetCommand")[0];
    expect(sent?.payload.value).toMatchObject({ operation: AssetOperation.SKILL_LOADOUT_SET, body: { case: "skillLoadoutSet", value: { equippedSkillIds: ["qmj_s1", ""] } } });
    const rejected = { violation: LoadoutViolation.FINISHER_WRONG_MANUAL, skillId: "qmj_q2", node: 0 };
    act(() => net.deliver(resultPayload(result(sent!.requestId, AssetResult.REJECTED, { operation: AssetOperation.SKILL_LOADOUT_SET, errorCode: ErrorCode.SKILL_LOADOUT_INVALID, loadoutRejected: rejected })), sent!.requestId));
    const expected = tr("loc.ui.art.violation", { rule: loadoutViolationText(rejected, (id) => `技:${id}`) ?? "" });
    expect(screen.getByTestId("art-violation").textContent).toBe(expected);
    fireEvent.click(screen.getAllByTestId("art-skill").find((b) => b.dataset["skillId"] === "qmj_q2")!);
    expect(screen.queryByTestId("art-violation")).toBeNull();
  });

  it("切换确认框的决定发 ui.confirm.decided（confirm_type manual_switch，费用取服务端下发；免费记 0）", () => {
    const telemetry = createBufferedTelemetry();
    openArts(telemetry, { ...ARTS, manualSwitch: { readyAtUnixMs: 0, nextCost: 1200, nextFree: false, currencyId: "spirit_stone", unlockNode: 3 } });
    const open = () => fireEvent.click(screen.getByRole("button", { name: tr("loc.ui.art.switch") }));
    open();
    fireEvent.click(screen.getByRole("button", { name: /取消/u }));
    open();
    fireEvent.click(screen.getByRole("button", { name: tr("loc.ui.art.confirm.ok") }));
    expect(telemetry.recent().filter((e) => e.name === "ui.confirm.decided")).toEqual([
      { name: "ui.confirm.decided", screen_id: "UI-ART-001", confirm_type: "manual_switch", risk_items: "", cost: 1200, accepted: false, cancel_reason: "cancel" },
      { name: "ui.confirm.decided", screen_id: "UI-ART-001", confirm_type: "manual_switch", risk_items: "", cost: 1200, accepted: true },
    ]);
  });
});
