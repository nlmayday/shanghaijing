// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { create } from "@bufbuild/protobuf";
import { AssetResult } from "../../../gen/shj/v1/asset_pb";
import { AttributeDetailViewSchema, AttributeSourceGroup } from "../../../gen/shj/v1/world_combat_pb";
import { tc } from "../../../i18n/character";
import { AssetOperation, ContainerKind, ItemLocation } from "../../../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { createAssetSession } from "../../../state/asset";
import { createFakeAssetNet } from "../../../state/asset/testing/fake-net";
import { container, instance, mark, result, resultPayload, sync, syncPayload } from "../../../state/asset/testing/fixtures";
import { applyAssetViewSync, EMPTY_ASSETS } from "../../../state/asset/view";
import { characterViewFromAssets, type EquipCatalog } from "./character-assets";
import type { AttrRow } from "./character-model";
import { ConnectedCharacterWindow } from "./ConnectedCharacterWindow";
import { EquipButton } from "./EquipButtons";

afterEach(cleanup);

const CATALOG: EquipCatalog = { name: (k) => `名:${k}` };
const ATTRS: AttrRow[] = [{ id: "attack", effective: 120, cap: null, overflow: 0, unit: "flat" }];
const IDENTITY = { name: "云游子", classId: "qmj", realmNode: 3, attrs: ATTRS };
const notBusy = () => false;

const view = () =>
  sync({
    full: true,
    configHash: "cfg-1",
    containers: [container(ContainerKind.BAG, "bag", 30, ["eq-9"], 1n), container(ContainerKind.EQUIPPED, "equip", 8, ["eq-2", "eq-5"], 4n, ["weapon", "ring"])],
    items: [
      instance("eq-2", { location: ItemLocation.EQUIPPED, qualityId: "bao", version: 6n, iconAssetId: "EQP_EQZJWPNQM_DEFAULT_ICON_V001" }),
      instance("eq-5", { location: ItemLocation.EQUIPPED, locked: true }),
      instance("eq-9"),
    ],
  });

describe("装备栏由资产视图填充", () => {
  it("没有穿戴容器时为空（窗口显示加载中）", () => {
    expect(characterViewFromAssets(EMPTY_ASSETS, IDENTITY, CATALOG, notBusy)).toBeNull();
  });

  it("按穿戴位放装备，名称、品阶、绑定、锁定取自视图；属性与身份由调用方给", () => {
    const c = characterViewFromAssets(applyAssetViewSync(EMPTY_ASSETS, view()), IDENTITY, CATALOG, notBusy);
    expect(c).toMatchObject({ name: "云游子", classId: "qmj", realmNode: 3, attrs: ATTRS });
    expect(Object.keys(c?.equipped ?? {}).sort()).toEqual(["ring", "weapon"]);
    expect(c?.equipped.weapon).toMatchObject({ instanceId: "eq-2", name: "名:cfg.item.eq_sword", quality: "bao", bound: false, locked: false, pending: false });
    expect(c?.equipped.ring?.locked).toBe(true);
  });

  // 后端 302d198c：图标取 ItemInstanceView.icon_asset_id；没给的装备不带 iconId（格子画“装”字）。
  it("装备图标取视图的 icon_asset_id", () => {
    const c = characterViewFromAssets(applyAssetViewSync(EMPTY_ASSETS, view()), IDENTITY, CATALOG, notBusy);
    expect(c?.equipped.weapon?.iconId).toBe("EQP_EQZJWPNQM_DEFAULT_ICON_V001");
    expect(c?.equipped.ring?.iconId).toBeUndefined();
  });

  it("待处理的装备标为 pending；不认识的穿戴位忽略", () => {
    const v = view();
    v.containers = [container(ContainerKind.EQUIPPED, "equip", 8, ["eq-2", "eq-5"], 4n, ["weapon", "unknown_slot"])];
    const c = characterViewFromAssets(applyAssetViewSync(EMPTY_ASSETS, v), IDENTITY, CATALOG, (id) => id === "eq-2");
    expect(c?.equipped.weapon?.pending).toBe(true);
    expect(Object.keys(c?.equipped ?? {})).toEqual(["weapon"]);
  });
});

function setup() {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("c"), clientBuild: "test" });
  session.start();
  return { net, session };
}

function loaded() {
  const s = setup();
  act(() => s.net.deliver(syncPayload(view()), s.net.sentOf("assetViewRequest")[0]?.requestId));
  return s;
}

const renderWindow = (session: ReturnType<typeof setup>["session"]) =>
  render(<ConnectedCharacterWindow session={session} identity={IDENTITY} catalog={CATALOG} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} />);

describe("接到资产会话的角色窗口：卸下", () => {
  it("快照前加载中", () => {
    const { session } = setup();
    renderWindow(session);
    expect(screen.queryByTestId("char-slots")).toBeNull();
  });

  it("右键武器卸下：只发一条命令（连点 5 次），带期望版本；结果前装备栏不变", () => {
    const { net, session } = loaded();
    renderWindow(session);
    const btn = document.querySelector("[data-slot='weapon'] button") as HTMLElement;
    for (let i = 0; i < 5; i += 1) fireEvent.contextMenu(btn);
    const sent = net.sentOf("assetCommand");
    expect(sent).toHaveLength(1);
    const cmd = sent[0]?.payload.case === "assetCommand" ? sent[0].payload.value : null;
    expect(cmd?.operation).toBe(AssetOperation.ITEM_UNEQUIP);
    expect(cmd?.body).toMatchObject({ case: "itemUnequip", value: { equipSlot: "weapon" } });
    expect(cmd?.expectedVersions[0]).toMatchObject({ targetId: "eq-2", version: 6n });
    expect(document.querySelector("[data-slot='weapon'] [data-state='ready']")).not.toBeNull();
  });

  it("成功回执附带的视图更新后，武器槽变空", () => {
    const { net, session } = loaded();
    renderWindow(session);
    fireEvent.contextMenu(document.querySelector("[data-slot='weapon'] button") as HTMLElement);
    const id = net.sentOf("assetCommand")[0]?.requestId ?? "";
    const after = sync({
      full: false,
      containers: [container(ContainerKind.EQUIPPED, "equip", 8, ["eq-5"], 5n, ["ring"])],
      removedItemIds: [],
    });
    act(() => net.deliver(resultPayload(result(id, AssetResult.SUCCESS, { operation: AssetOperation.ITEM_UNEQUIP, views: after })), id));
    expect(document.querySelector("[data-slot='weapon'] [data-state='empty']")).not.toBeNull();
  });

  it("被拒：装备栏不变并显示原因", () => {
    const { net, session } = loaded();
    renderWindow(session);
    fireEvent.contextMenu(document.querySelector("[data-slot='weapon'] button") as HTMLElement);
    const id = net.sentOf("assetCommand")[0]?.requestId ?? "";
    act(() => net.deliver(resultPayload(result(id, AssetResult.REJECTED, { errorCode: ErrorCode.WORLD_IN_COMBAT })), id));
    expect(document.querySelector("[data-slot='weapon'] [data-state='ready']")).not.toBeNull();
    expect(screen.getByText(/战斗/u)).toBeTruthy();
  });

  it("该装备被服务端标为待处理时右键不卸下", () => {
    const { net, session } = setup();
    const v = view();
    v.pending = [mark("x-1", AssetOperation.ITEM_DISCARD, ["eq-2"])];
    act(() => net.deliver(syncPayload(v), net.sentOf("assetViewRequest")[0]?.requestId));
    renderWindow(session);
    fireEvent.contextMenu(document.querySelector("[data-slot='weapon'] button") as HTMLElement);
    expect(net.sentOf("assetCommand")).toHaveLength(0);
  });
});

describe("穿戴按钮", () => {
  it("点击发 itemEquip，带实例版本；连点一条", () => {
    const { net, session } = loaded();
    render(<EquipButton session={session} instanceId="eq-9" equipSlot="weapon" />);
    const btn = screen.getByRole("button", { name: "穿戴" });
    fireEvent.click(btn);
    fireEvent.click(btn);
    const sent = net.sentOf("assetCommand");
    expect(sent).toHaveLength(1);
    const cmd = sent[0]?.payload.case === "assetCommand" ? sent[0].payload.value : null;
    expect(cmd?.body).toMatchObject({ case: "itemEquip", value: { instanceId: "eq-9", equipSlot: "weapon" } });
  });

  it("服务端的不能穿原因（门派不符、境界不足、战斗中）禁用并说明，不发命令", () => {
    const { net, session } = loaded();
    render(<EquipButton session={session} instanceId="eq-9" equipSlot="weapon" blockedBy={ErrorCode.EQUIP_REQUIREMENT_UNMET} />);
    fireEvent.click(screen.getByRole("button", { name: "穿戴" }));
    expect(net.sentOf("assetCommand")).toHaveLength(0);
    expect(document.querySelector("[data-state='disabled']")).not.toBeNull();
  });
});

describe("属性明细接到角色窗口（UI-CHAR-002）", () => {
  it("服务端明细的装备来源按实例 ID 显示物品名；点开攻击行看到", () => {
    const s = loaded();
    const detail = create(AttributeDetailViewSchema, {
      panelVersion: 1n,
      attributes: [{ statId: "ATK_MIN", value: 120n, sources: [{ group: AttributeSourceGroup.EQUIPMENT, sourceId: "eq-2", rawValue: 120n, effectiveValue: 120n }] }],
    });
    render(<ConnectedCharacterWindow session={s.session} identity={IDENTITY} catalog={CATALOG} detail={detail} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: new RegExp(tc("loc.ui.char.attr.attack")) }));
    expect(screen.getByTestId("char-attr-attack-detail").textContent).toContain("名:cfg.item.eq_sword");
  });
});
